// Главная работа агента: запуск и остановка реплик как ОБЫЧНЫХ ПРОЦЕССОВ Linux.
// Никаких контейнеров — это требование задания («без использования контейнеризации»).
package main

import (
	"log"
	"net"     // чтобы найти свободный порт
	"os"      // переменные окружения, вывод процесса
	"os/exec" // запуск внешних программ — сердце агента
	"strconv"
	"sync" // мьютекс
	"time"

	// Наш общий пакет со структурами (shared/types.go). Путь = имя модуля из go.mod + папка.
	"practice-back-kt1/shared"
)

// runningReplica — одна реплика в памяти агента: информация о ней + сам процесс.
type runningReplica struct {
	info    shared.ReplicaInfo
	process *exec.Cmd // через него можно убить процесс (Kill) и дождаться завершения (Wait)
}

// Agent — состояние агента.
type Agent struct {
	// mutex («замок») защищает map replicas. HTTP-запросы обрабатываются параллельно,
	// и без замка два запроса могли бы одновременно менять map → программа упадёт.
	mutex sync.Mutex
	// Отдельный замок на скачивание: если два запуска придут одновременно,
	// второй подождёт, пока первый докачает файл, а не будет писать в тот же файл.
	downloadMutex sync.Mutex
	// Все реплики этого хоста: ключ — ID реплики.
	replicas      map[string]*runningReplica
	controllerURL string
	workDirectory string
	hostName      string
}

// newAgent — создать агента с пустым списком реплик.
// Важно: список живёт только в памяти. Перезапуск агента = systemd убивает и все его реплики,
// контроллер это увидит и поднимет их заново.
func newAgent(controllerURL string, workDirectory string, hostName string) *Agent {
	return &Agent{
		replicas:      map[string]*runningReplica{},
		controllerURL: controllerURL,
		workDirectory: workDirectory,
		hostName:      hostName,
	}
}

// startReplica — ЗАПУСК РЕПЛИКИ. Вызывается из handlers.go, когда контроллер прислал POST /replicas.
func (agent *Agent) startReplica(request shared.StartReplicaRequest) (shared.ReplicaInfo, error) {
	// 1. Убедиться, что бинарник сервиса есть на хосте; если нет — скачать у контроллера (download.go).
	//    Так новый хост не требует ручной установки сервиса — достаточно агента.
	binaryPath, err := agent.downloadArtifact(request.Launch.Artifact)
	if err != nil {
		return shared.ReplicaInfo{}, err
	}

	// 2. Найти свободный порт, чтобы несколько реплик на одном хосте не конфликтовали.
	port, err := findFreePort()
	if err != nil {
		return shared.ReplicaInfo{}, err
	}

	// 3. Подготовить команду запуска: путь к бинарнику + аргументы из конфига.
	//    Три точки (...) — «развернуть список в отдельные аргументы».
	process := exec.Command(binaryPath, request.Launch.Args...)
	// Переменные окружения для реплики: берём окружение агента и добавляем свои.
	process.Env = os.Environ()
	process.Env = append(process.Env, "PORT="+strconv.Itoa(port))            // на каком порту слушать
	process.Env = append(process.Env, "REPLICA_ID="+request.ReplicaID)        // кто я
	process.Env = append(process.Env, "HOST_NAME="+agent.hostName)            // где я
	// Плюс переменные из конфигурации запуска (CLUB_NAME, WORK_MS из services/club.json).
	for name, value := range request.Launch.Env {
		process.Env = append(process.Env, name+"="+value)
	}
	// Вывод реплики идёт в вывод агента → его видно в `journalctl -u agent`.
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr

	// 4. Запустить процесс. Start не ждёт завершения — программа работает в фоне.
	err = process.Start()
	if err != nil {
		return shared.ReplicaInfo{}, err
	}

	// 5. Запомнить реплику.
	replica := &runningReplica{
		info: shared.ReplicaInfo{
			ReplicaID: request.ReplicaID,
			Service:   request.Service,
			Port:      port,
			Running:   true,
			StartedAt: time.Now(),
		},
		process: process,
	}

	// Меняем общий map только под замком.
	agent.mutex.Lock()
	agent.replicas[request.ReplicaID] = replica
	agent.mutex.Unlock()

	// 6. В отдельной горутине ждём, когда процесс завершится (см. ниже).
	go agent.waitUntilReplicaExits(replica)

	log.Printf("запущена реплика %s на порту %d", request.ReplicaID, port)
	// Возвращаем контроллеру порт — по нему контроллер будет слать запросы и проверки здоровья.
	return replica.info, nil
}

// waitUntilReplicaExits — «сторож» реплики. Wait блокируется, пока процесс жив.
// Как только процесс завершился (упал, или его убили через pkill) — помечаем Running = false.
// Это ключ к сценарию «СПП останавливается»: в следующем опросе контроллер увидит
// running: false, запишет событие «реплика остановилась» и поднимет новую.
func (agent *Agent) waitUntilReplicaExits(replica *runningReplica) {
	replica.process.Wait()

	agent.mutex.Lock()
	replica.info.Running = false
	agent.mutex.Unlock()

	log.Printf("реплика %s завершилась", replica.info.ReplicaID)
}

// stopReplica — УДАЛЕНИЕ РЕПЛИКИ по команде контроллера (DELETE /replicas/{id}).
// Возвращает false, если такой реплики нет.
func (agent *Agent) stopReplica(replicaID string) bool {
	agent.mutex.Lock()
	replica, found := agent.replicas[replicaID]
	// Запоминаем «работала ли» ещё под замком, чтобы не читать поле без защиты.
	isRunning := found && replica.info.Running
	// Сразу удаляем из списка — контроллер больше её не увидит.
	delete(agent.replicas, replicaID)
	agent.mutex.Unlock()

	if !found {
		return false
	}

	// Если процесс ещё жив — убиваем. Если уже умер сам — просто убрали запись.
	if isRunning {
		replica.process.Process.Kill()
	}
	log.Printf("реплика %s удалена", replicaID)
	return true
}

// listReplicas — копия списка реплик для ответа на GET /replicas.
func (agent *Agent) listReplicas() []shared.ReplicaInfo {
	agent.mutex.Lock()
	// defer — выполнить Unlock при выходе из функции, что бы ни случилось.
	defer agent.mutex.Unlock()

	result := []shared.ReplicaInfo{}
	for _, replica := range agent.replicas {
		result = append(result, replica.info)
	}
	return result
}

// findFreePort — хитрость: просим ОС открыть порт ":0" — ОС сама выберет свободный.
// Узнаём, какой выбран, и сразу закрываем — теперь этот порт отдадим реплике.
func findFreePort() (int, error) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	return port, nil
}
