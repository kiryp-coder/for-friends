// СЕРВИС-АГЕНТ (СА). Работает на КАЖДОМ хосте кластера как служба systemd
// (deploy/systemd/agent.service). Сам ничего не решает — только выполняет команды контроллера:
// «запусти реплику», «удали реплику», «покажи, что у тебя запущено».
package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	// Все настройки агента — из переменных окружения.
	// На ВМ их задаёт файл службы agent.service (строки Environment=...),
	// а туда CONTROLLER_URL подставляет скрипт deploy/install-agent.sh.
	agentPort := readEnv("AGENT_PORT", "9000")
	controllerURL := readEnv("CONTROLLER_URL", "http://127.0.0.1:8080")
	// Папка, куда агент складывает скачанные бинарники сервисов (/opt/cluster/agent-data).
	workDirectory := readEnv("AGENT_WORK_DIR", "agent-data")
	// Имя машины (vm1, vm2...) — агент сообщает его контроллеру, оно видно в /status.
	// "_" — игнорируем ошибку: в худшем случае имя будет пустым.
	hostName, _ := os.Hostname()

	// Создаём объект агента (agent.go): в нём хранится список запущенных реплик.
	agent := newAgent(controllerURL, workDirectory, hostName)

	// Маршруты HTTP API агента. Их вызывает ТОЛЬКО контроллер (agent_client.go),
	// снаружи порт 9000 закрыт firewall'ом.
	router := http.NewServeMux()
	router.HandleFunc("GET /replicas", agent.handleListReplicas)        // что запущено
	router.HandleFunc("POST /replicas", agent.handleStartReplica)       // запустить реплику
	router.HandleFunc("DELETE /replicas/{id}", agent.handleStopReplica) // удалить реплику; {id} — часть пути

	// "go" запускает функцию в отдельной горутине (параллельно), чтобы она работала
	// одновременно с HTTP-сервером. Регистрация повторяется каждые 10 секунд (register.go).
	// Если её убрать — новый хост придётся добавлять в контроллер вручную (POST /hosts).
	go registerAtControllerForever(controllerURL, agentPort)

	log.Printf("агент %s слушает порт %s, контроллер %s", hostName, agentPort, controllerURL)
	log.Fatal(http.ListenAndServe(":"+agentPort, router))
}

// readEnv — переменная окружения или значение по умолчанию.
func readEnv(name string, defaultValue string) string {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue
	}
	return value
}
