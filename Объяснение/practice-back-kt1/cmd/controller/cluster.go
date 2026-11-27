// СОСТОЯНИЕ КЛАСТЕРА в памяти контроллера + мелкие помощники для подсчётов.
// Базы данных нет (требование задания) — всё хранится в обычных map'ах.
//
// ВАЖНОЕ ПРАВИЛО ЭТОГО ФАЙЛА: функции-помощники (addEvent, hostName, count...)
// НЕ захватывают мьютекс сами. Их вызывают только из функций, которые УЖЕ сделали
// cluster.mutex.Lock(). Если вызвать Lock второй раз в той же горутине — программа зависнет навсегда
// (мьютекс в Go не «повторно входимый»).
package main

import (
	"crypto/rand"  // случайные байты для ID реплик
	"encoding/hex" // байты → строка из 0-9a-f
	"fmt"
	"log"
	"net"
	"sort"
	"sync"
	"time"
)

// Host — один хост (машина с агентом).
type Host struct {
	Address string // "172.26.135.160:9000" — адрес агента, по нему хост и идентифицируется
	Name    string // "vm2" — имя машины, агент сообщает его в каждом отчёте
	IsUp    bool   // отвечает ли агент; false → хост «down», его реплики не считаются
}

// Replica — одна реплика сервиса, как её видит контроллер.
type Replica struct {
	ID          string    // "club-a1b2c3"
	Service     string    // "club"
	HostAddress string    // адрес агента, на хосте которого она запущена
	Address     string    // "IP:порт" самой реплики — сюда идут запросы клиентов и /health
	StartedAt   time.Time // для расчёта времени работы (uptime) в /status
	// IsHealthy — прошла ли последнюю проверку /health. Только здоровые получают запросы.
	IsHealthy bool
	// Сколько проверок подряд провалено. 3 подряд → реплику перезапускаем.
	FailedHealthChecks int
}

// Service — состояние одного сервиса (у нас один — club).
type Service struct {
	Config ServiceConfig // настройки из services/club.json
	// Базовое число реплик: сначала из конфига (3), потом его меняет ручной запрос /scale.
	BaseReplicas int
	// Дополнительные реплики «под нагрузку» — их добавляет и убирает autoscaler.go.
	// Нужное число = BaseReplicas + ExtraReplicas.
	ExtraReplicas int
	// Сколько запросов пришло через прокси с прошлого замера (proxy.go увеличивает, autoscaler.go обнуляет).
	RequestCounter int
	// Последний посчитанный показатель «запросов в секунду» — виден в /status.
	RequestsPerSecond float64
	// Счётчик для балансировки по кругу (round-robin) в proxy.go.
	RoundRobinCounter int
}

// Event — одна запись журнала событий, видна в /status → events.
// Именно по событиям на защите видно, ЧТО и ПОЧЕМУ сделал кластер.
type Event struct {
	Time    string `json:"time"`
	Message string `json:"message"`
}

// Cluster — всё состояние кластера целиком.
type Cluster struct {
	// Один мьютекс на всё состояние. Его используют: цикл согласования, автомасштабирование,
	// прокси (каждый клиентский запрос), /status, /scale — все они работают параллельно.
	mutex    sync.Mutex
	hosts    map[string]*Host    // ключ — адрес агента
	replicas map[string]*Replica // ключ — ID реплики
	services map[string]*Service // ключ — имя сервиса
	events   []Event             // последние события, старые в начале
	agents   *AgentClient        // «телефон» для связи с агентами (agent_client.go)
}

// Храним только последние 30 событий, чтобы память не росла бесконечно.
const maxEventsToKeep = 30

// newCluster — пустой кластер + сервисы из конфигов.
func newCluster(serviceConfigs []ServiceConfig) *Cluster {
	cluster := &Cluster{
		hosts:    map[string]*Host{},
		replicas: map[string]*Replica{},
		services: map[string]*Service{},
		agents:   newAgentClient(),
	}
	for _, serviceConfig := range serviceConfigs {
		cluster.services[serviceConfig.Name] = &Service{
			Config: serviceConfig,
			// Состояние по умолчанию — «кластер стартует с заданным количеством реплик».
			BaseReplicas: serviceConfig.BaseReplicas,
		}
	}
	return cluster
}

// addHost — добавить хост, если его ещё нет. Вызывается: при старте (объявленные хосты),
// из POST /hosts (вручную) и из POST /hosts/register (агент сам, каждые 10 с).
// Хост добавляется с IsUp = false; «на связи» он станет после первого удачного опроса.
func (cluster *Cluster) addHost(address string) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	_, alreadyKnown := cluster.hosts[address]
	if alreadyKnown {
		return // повторная регистрация — ничего не делаем
	}
	// Пока имя неизвестно, показываем адрес. Настоящее имя придёт в отчёте агента.
	cluster.hosts[address] = &Host{Address: address, Name: address}
	cluster.addEvent("добавлен хост %s", address)
}

// addEvent — записать событие в журнал и в лог службы (journalctl -u controller).
// format и values — как в Printf: "запущена реплика %s", "club-a1".
// ВЫЗЫВАТЬ ТОЛЬКО ПОД ЗАМКОМ.
func (cluster *Cluster) addEvent(format string, values ...any) {
	message := fmt.Sprintf(format, values...)
	log.Println(message)

	event := Event{Time: time.Now().Format("15:04:05"), Message: message} // формат «часы:минуты:секунды»
	cluster.events = append(cluster.events, event)
	// Слишком много — выкидываем самое старое (первое).
	if len(cluster.events) > maxEventsToKeep {
		cluster.events = cluster.events[1:]
	}
}

// hostName — красивое имя хоста по адресу (для событий и /status). Под замком.
func (cluster *Cluster) hostName(hostAddress string) string {
	host, found := cluster.hosts[hostAddress]
	if !found {
		return hostAddress
	}
	return host.Name
}

// sortedHostAddresses — адреса всех хостов по алфавиту.
// Зачем сортировать: порядок обхода map в Go СЛУЧАЙНЫЙ. С сортировкой поведение
// предсказуемое (например, при равной загрузке выбирается один и тот же хост). Под замком.
func (cluster *Cluster) sortedHostAddresses() []string {
	addresses := []string{}
	for address := range cluster.hosts {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	return addresses
}

// countReplicasOnEachWorkingHost — «сколько реплик на каждом РАБОЧЕМ хосте».
// Основа балансировки между нодами: новые реплики — туда, где меньше. Под замком.
func (cluster *Cluster) countReplicasOnEachWorkingHost() map[string]int {
	replicasOnHost := map[string]int{}
	// Сначала каждому рабочему хосту ставим 0 — чтобы пустой новый хост тоже попал в список.
	for address, host := range cluster.hosts {
		if host.IsUp {
			replicasOnHost[address] = 0
		}
	}
	// Потом считаем реплики.
	for _, replica := range cluster.replicas {
		_, hostIsWorking := replicasOnHost[replica.HostAddress]
		if hostIsWorking {
			replicasOnHost[replica.HostAddress]++
		}
	}
	return replicasOnHost
}

// countReplicasOfService — сколько реплик сервиса сейчас числится (и здоровых, и запускающихся). Под замком.
func (cluster *Cluster) countReplicasOfService(serviceName string) int {
	count := 0
	for _, replica := range cluster.replicas {
		if replica.Service == serviceName {
			count++
		}
	}
	return count
}

// countHealthyReplicasOfService — сколько из них здоровых (для /status). Под замком.
func (cluster *Cluster) countHealthyReplicasOfService(serviceName string) int {
	count := 0
	for _, replica := range cluster.replicas {
		if replica.Service == serviceName && replica.IsHealthy {
			count++
		}
	}
	return count
}

// hostIP — из "172.26.135.160:9000" достать "172.26.135.160".
// Нужно, чтобы собрать адрес реплики: IP хоста + порт, который выбрал агент.
func hostIP(hostAddress string) string {
	ip, _, err := net.SplitHostPort(hostAddress)
	if err != nil {
		return hostAddress
	}
	return ip
}

// newReplicaID — уникальный ID вида "club-a1b2c3": имя сервиса + 6 случайных hex-символов.
// Случайный, а не порядковый номер, чтобы после перезапуска контроллера новые ID
// не совпали с ID уже работающих реплик.
func newReplicaID(serviceName string) string {
	randomBytes := make([]byte, 3)
	rand.Read(randomBytes)
	return serviceName + "-" + hex.EncodeToString(randomBytes)
}
