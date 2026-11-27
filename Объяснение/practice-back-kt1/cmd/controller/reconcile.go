// ГЛАВНЫЙ ЦИКЛ КОНТРОЛЛЕРА — «цикл согласования» (reconcile loop).
// Идея та же, что в Kubernetes: мы храним ЖЕЛАЕМОЕ состояние («нужно 5 реплик»),
// а цикл каждые 2 секунды смотрит на РЕАЛЬНОЕ состояние и исправляет разницу.
// Отсюда сразу получаются почти все требования задания:
//   - найти сервисы на объявленных хостах        → refreshAllHosts (discovery)
//   - мониторинг состояния                        → refreshAllHosts + checkHealthOfAllReplicas
//   - поддерживать нужное число работающих реплик → adjustReplicaCount
//   - балансировка числа сервисов между нодами    → findLeastLoadedHost + rebalanceHosts
//
// ПРАВИЛО ПРО ЗАМОК: сетевые запросы (к агентам, к репликам) делаются БЕЗ замка.
// Иначе пока ждём ответ от выключенной ВМ (до 2 с), прокси не смог бы обслуживать клиентов.
// Поэтому везде схема: «под замком скопировать данные → отпустить → сходить в сеть → под замком записать результат».
package main

import (
	"strconv"
	"time"

	"practice-back-kt1/shared"
)

// После 3 проваленных проверок /health подряд реплика считается сломанной и перезапускается.
// Не 1 — чтобы одна случайная задержка не убивала здоровую реплику.
const failedChecksBeforeRestart = 3

// runReconcileLoop — бесконечный цикл, запускается из main.go через go (в отдельной горутине).
func (cluster *Cluster) runReconcileLoop(interval time.Duration) {
	for {
		cluster.reconcileOnce()
		time.Sleep(interval)
	}
}

// reconcileOnce — один «оборот» цикла: 4 шага по порядку.
func (cluster *Cluster) reconcileOnce() {
	cluster.refreshAllHosts()          // 1. спросить у всех агентов, что у них запущено
	cluster.checkHealthOfAllReplicas() // 2. проверить /health каждой реплики
	for _, serviceName := range cluster.serviceNames() {
		cluster.adjustReplicaCount(serviceName) // 3. довести число реплик до нужного
	}
	cluster.rebalanceHosts() // 4. выровнять реплики между хостами
}

// ---------- ШАГ 1. Опрос агентов (service discovery + мониторинг хостов) ----------

func (cluster *Cluster) refreshAllHosts() {
	// Копия списка адресов под замком — дальше работаем с копией без замка.
	cluster.mutex.Lock()
	hostAddresses := cluster.sortedHostAddresses()
	cluster.mutex.Unlock()

	for _, hostAddress := range hostAddresses {
		report, err := cluster.agents.listReplicas(hostAddress)
		// Агент не ответил за 2 с (ВМ выключена, агент упал) → хост недоступен.
		if err != nil {
			cluster.markHostDown(hostAddress)
			continue
		}

		// Агент ответил → обновляем знания о хосте и его репликах.
		// В ответ получаем ID реплик, процессы которых завершились.
		stoppedReplicaIDs := cluster.applyHostReport(hostAddress, report)
		// Просим агента удалить записи о мёртвых репликах, чтобы они не висели у него в списке.
		for _, replicaID := range stoppedReplicaIDs {
			cluster.agents.stopReplica(hostAddress, replicaID)
		}
	}
}

// markHostDown — СЦЕНАРИЙ «хост с СА останавливается».
func (cluster *Cluster) markHostDown(hostAddress string) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	// Хост мог быть удалён в этом же обороте (см. forgetOldAddressOfHost) — тогда ничего не делаем.
	// Без этой проверки host был бы nil и программа упала бы.
	host, found := cluster.hosts[hostAddress]
	if !found {
		return
	}
	// Событие пишем только при ПЕРЕХОДЕ из up в down, а не каждые 2 секунды.
	if host.IsUp {
		host.IsUp = false
		cluster.addEvent("хост %s не отвечает", host.Name)
	}

	// Все реплики этого хоста считаем потерянными и вычёркиваем.
	// На шаге 3 (adjustReplicaCount) их станет меньше нужного — и контроллер поднимет замену
	// на живых хостах. Это и есть отказоустойчивость.
	for replicaID, replica := range cluster.replicas {
		if replica.HostAddress == hostAddress {
			delete(cluster.replicas, replicaID)
			cluster.addEvent("реплика %s потеряна вместе с хостом %s", replicaID, host.Name)
		}
	}
}

// applyHostReport — сравнить отчёт агента с тем, что знает контроллер.
func (cluster *Cluster) applyHostReport(hostAddress string, report shared.AgentReport) []string {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	host, found := cluster.hosts[hostAddress]
	if !found {
		return []string{}
	}
	host.Name = report.HostName // имя машины (vm2) приходит от агента
	if !host.IsUp {
		host.IsUp = true
		cluster.addEvent("хост %s (%s) на связи", host.Name, hostAddress)
	}
	// Если этот же хост раньше был известен под другим IP — убрать старую запись.
	cluster.forgetOldAddressOfHost(host)

	replicaIsOnAgent := map[string]bool{} // какие ID есть в отчёте агента
	stoppedReplicaIDs := []string{}       // какие процессы завершились

	for _, replicaInfo := range report.Replicas {
		replicaID := replicaInfo.ReplicaID
		replicaIsOnAgent[replicaID] = true
		_, isKnown := cluster.replicas[replicaID]

		// СЦЕНАРИЙ «СПП останавливается»: агент сообщил running: false.
		if !replicaInfo.Running {
			stoppedReplicaIDs = append(stoppedReplicaIDs, replicaID)
			if isKnown {
				// Вычёркиваем → на шаге 3 реплик станет меньше нужного → поднимется новая.
				delete(cluster.replicas, replicaID)
				cluster.addEvent("реплика %s на хосте %s остановилась", replicaID, host.Name)
			}
			continue
		}

		// SERVICE DISCOVERY: агент знает работающую реплику, а контроллер — нет.
		// Так бывает после перезапуска контроллера: он «забыл» всё, но реплики продолжают работать.
		// Не убиваем их, а принимаем в кластер («нашли сервис на объявленном хосте»).
		_, serviceIsKnown := cluster.services[replicaInfo.Service]
		if !isKnown && serviceIsKnown {
			cluster.replicas[replicaID] = &Replica{
				ID:          replicaID,
				Service:     replicaInfo.Service,
				HostAddress: hostAddress,
				// Адрес реплики = IP хоста + порт, который выбрал агент.
				Address:   hostIP(hostAddress) + ":" + strconv.Itoa(replicaInfo.Port),
				StartedAt: replicaInfo.StartedAt,
			}
			cluster.addEvent("найдена работающая реплика %s на хосте %s", replicaID, host.Name)
		}
	}

	// Обратная проверка: контроллер думает, что реплика есть на хосте, а агент о ней не знает
	// (например, агент перезапустился и потерял свой список). Вычёркиваем.
	for replicaID, replica := range cluster.replicas {
		if replica.HostAddress == hostAddress && !replicaIsOnAgent[replicaID] {
			delete(cluster.replicas, replicaID)
			cluster.addEvent("реплика %s пропала с хоста %s", replicaID, host.Name)
		}
	}

	return stoppedReplicaIDs
}

// forgetOldAddressOfHost — ВМ в Hyper-V после перезапуска может получить НОВЫЙ IP.
// Агент тогда регистрируется с нового адреса, а старая запись висела бы «down» навсегда.
// Если есть недоступный хост с тем же именем, но другим адресом — удаляем его. Под замком.
func (cluster *Cluster) forgetOldAddressOfHost(host *Host) {
	for oldAddress, oldHost := range cluster.hosts {
		if oldAddress != host.Address && oldHost.Name == host.Name && !oldHost.IsUp {
			// В Go можно удалять из map прямо во время обхода — это безопасно.
			delete(cluster.hosts, oldAddress)
			cluster.addEvent("хост %s сменил адрес: %s -> %s", host.Name, oldAddress, host.Address)
		}
	}
}

// ---------- ШАГ 2. Проверка здоровья реплик (health check) ----------

func (cluster *Cluster) checkHealthOfAllReplicas() {
	// Копируем реплики (именно значения *replica, а не указатели), чтобы дальше работать без замка.
	cluster.mutex.Lock()
	replicasToCheck := []Replica{}
	for _, replica := range cluster.replicas {
		replicasToCheck = append(replicasToCheck, *replica)
	}
	cluster.mutex.Unlock()

	for _, replica := range replicasToCheck {
		// healthPath из конфига сервиса ("/health"). map services после старта не меняется,
		// поэтому читать его без замка безопасно.
		healthPath := cluster.services[replica.Service].Config.Launch.HealthPath
		isHealthy := cluster.agents.isReplicaHealthy(replica.Address, healthPath)

		needsRestart := cluster.saveHealthResult(replica.ID, isHealthy)
		if needsRestart {
			// Процесс жив, но не отвечает (завис) → убиваем. На шаге 3 поднимется новая.
			cluster.stopReplica(replica, "не отвечает на проверку здоровья")
		}
	}
}

// saveHealthResult — записать результат проверки. Возвращает true, если пора перезапускать.
func (cluster *Cluster) saveHealthResult(replicaID string, isHealthy bool) bool {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	// Реплику могли удалить, пока мы её проверяли.
	replica, found := cluster.replicas[replicaID]
	if !found {
		return false
	}

	if isHealthy {
		replica.IsHealthy = true // теперь прокси будет слать ей запросы
		replica.FailedHealthChecks = 0
		return false
	}

	replica.IsHealthy = false // прокси перестаёт слать ей запросы сразу
	replica.FailedHealthChecks++
	return replica.FailedHealthChecks >= failedChecksBeforeRestart
}

// ---------- ШАГ 3. Довести число реплик до нужного ----------

// adjustReplicaCount — СЦЕНАРИИ «увеличение / уменьшение количества реплик»
// и «поддержание нужного количества работоспособных реплик».
func (cluster *Cluster) adjustReplicaCount(serviceName string) {
	cluster.mutex.Lock()
	service := cluster.services[serviceName]
	// Нужное = базовое (из конфига или ручного запроса) + добавленные автомасштабированием.
	desiredCount := service.BaseReplicas + service.ExtraReplicas
	currentCount := cluster.countReplicasOfService(serviceName)
	cluster.mutex.Unlock()

	// Не хватает — запускаем по одной на САМОМ СВОБОДНОМ хосте.
	// Так новые реплики сами попадают на только что добавленную ноду (у неё 0 реплик).
	for currentCount < desiredCount {
		hostAddress, found := cluster.findLeastLoadedHost()
		if !found {
			return // нет ни одного рабочего хоста — запускать негде, попробуем через 2 с
		}
		err := cluster.startReplica(serviceName, hostAddress)
		if err != nil {
			return // ошибка уже записана в события, повторим на следующем обороте
		}
		currentCount++
	}

	// Лишние — удаляем по одной с САМОГО ЗАГРУЖЕННОГО хоста, чтобы хосты оставались ровными.
	for currentCount > desiredCount {
		replica, found := cluster.findReplicaOnMostLoadedHost(serviceName)
		if !found {
			return
		}
		cluster.stopReplica(replica, "нужно меньше реплик")
		currentCount--
	}
}

// ---------- ШАГ 4. Балансировка между хостами ----------

// rebalanceHosts — если на одном хосте реплик на 2+ больше, чем на другом, переносим одну.
// Пример: vm2 вернулась после выключения с 0 репликами, а на vm1 их 4 → переносим.
// За один оборот переносим только одну реплику — плавно, без «скачков».
func (cluster *Cluster) rebalanceHosts() {
	cluster.mutex.Lock()
	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	cluster.mutex.Unlock()

	// Ищем самый загруженный и самый свободный хост обычным перебором.
	fullestHost := ""
	emptiestHost := ""
	for hostAddress, count := range replicasOnHost {
		if fullestHost == "" || count > replicasOnHost[fullestHost] {
			fullestHost = hostAddress
		}
		if emptiestHost == "" || count < replicasOnHost[emptiestHost] {
			emptiestHost = hostAddress
		}
	}

	// Разница 0 или 1 — уже ровно (3 реплики на 2 хоста ровнее, чем 2+1, не разложить).
	difference := replicasOnHost[fullestHost] - replicasOnHost[emptiestHost]
	if difference < 2 {
		return
	}

	replicaToMove, found := cluster.findAnyReplicaOnHost(fullestHost)
	if !found {
		return
	}

	// Сначала запускаем новую на свободном хосте, и только потом гасим старую —
	// так число работающих реплик не проседает (клиенты не замечают переноса).
	err := cluster.startReplica(replicaToMove.Service, emptiestHost)
	if err != nil {
		return
	}
	cluster.stopReplica(replicaToMove, "перенесена на менее загруженный хост")
}

// ---------- Действия: запустить / остановить реплику ----------

// startReplica — попросить агента запустить реплику и записать её в кластер.
func (cluster *Cluster) startReplica(serviceName string, hostAddress string) error {
	// Конфигурация запуска берётся из services/club.json и уходит агенту в запросе.
	cluster.mutex.Lock()
	launchConfig := cluster.services[serviceName].Config.Launch
	cluster.mutex.Unlock()

	startRequest := shared.StartReplicaRequest{
		ReplicaID: newReplicaID(serviceName), // уникальный ID придумывает контроллер
		Service:   serviceName,
		Launch:    launchConfig,
	}

	// Сетевой запрос — без замка.
	replicaInfo, err := cluster.agents.startReplica(hostAddress, startRequest)

	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	if err != nil {
		cluster.addEvent("не удалось запустить реплику на хосте %s: %v", cluster.hostName(hostAddress), err)
		return err
	}

	// Новая реплика пока не здорова (IsHealthy = false, состояние "starting").
	// Запросы на неё пойдут после первой успешной проверки /health (через ≤ 2 с).
	cluster.replicas[startRequest.ReplicaID] = &Replica{
		ID:          startRequest.ReplicaID,
		Service:     serviceName,
		HostAddress: hostAddress,
		Address:     hostIP(hostAddress) + ":" + strconv.Itoa(replicaInfo.Port),
		StartedAt:   replicaInfo.StartedAt,
	}
	cluster.addEvent("запущена реплика %s на хосте %s", startRequest.ReplicaID, cluster.hostName(hostAddress))
	return nil
}

// stopReplica — попросить агента удалить реплику и вычеркнуть её. reason попадает в событие.
func (cluster *Cluster) stopReplica(replica Replica, reason string) {
	// Ошибку не проверяем: если агент недоступен, реплика всё равно для нас потеряна.
	cluster.agents.stopReplica(replica.HostAddress, replica.ID)

	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	delete(cluster.replicas, replica.ID)
	cluster.addEvent("остановлена реплика %s на хосте %s: %s", replica.ID, cluster.hostName(replica.HostAddress), reason)
}

// ---------- Поиск: куда ставить, что убирать ----------

// findLeastLoadedHost — рабочий хост с наименьшим числом реплик.
// Возвращает (адрес, true) или ("", false), если рабочих хостов нет.
func (cluster *Cluster) findLeastLoadedHost() (string, bool) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	bestHost := ""
	// Обходим в отсортированном порядке, чтобы при равенстве выбор был предсказуемым.
	for _, hostAddress := range cluster.sortedHostAddresses() {
		count, hostIsWorking := replicasOnHost[hostAddress]
		if !hostIsWorking {
			continue // хост down — на него не ставим
		}
		if bestHost == "" || count < replicasOnHost[bestHost] {
			bestHost = hostAddress
		}
	}
	return bestHost, bestHost != ""
}

// findReplicaOnMostLoadedHost — реплика сервиса, стоящая на самом загруженном хосте.
// Возвращаем КОПИЮ реплики (Replica, а не *Replica), чтобы дальше работать без замка.
func (cluster *Cluster) findReplicaOnMostLoadedHost(serviceName string) (Replica, bool) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	var bestReplica *Replica // nil = пока ничего не нашли
	for _, replica := range cluster.replicas {
		if replica.Service != serviceName {
			continue
		}
		if bestReplica == nil || replicasOnHost[replica.HostAddress] > replicasOnHost[bestReplica.HostAddress] {
			bestReplica = replica
		}
	}

	if bestReplica == nil {
		return Replica{}, false
	}
	return *bestReplica, true
}

// findAnyReplicaOnHost — любая реплика на указанном хосте (для переноса).
func (cluster *Cluster) findAnyReplicaOnHost(hostAddress string) (Replica, bool) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	for _, replica := range cluster.replicas {
		if replica.HostAddress == hostAddress {
			return *replica, true
		}
	}
	return Replica{}, false
}

// serviceNames — список имён сервисов (у нас ["club"]).
func (cluster *Cluster) serviceNames() []string {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	names := []string{}
	for name := range cluster.services {
		names = append(names, name)
	}
	return names
}
