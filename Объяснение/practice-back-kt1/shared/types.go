// Пакет shared — «общий словарь» контроллера и агента.
// Здесь только описания структур данных, которые ходят по сети между ними в формате JSON.
// Если бы каждая программа описывала их сама, легко было бы ошибиться в имени поля —
// и контроллер с агентом перестали бы понимать друг друга.
package shared

// time нужен для поля StartedAt (время запуска реплики).
import "time"

// LaunchConfig — КОНФИГУРАЦИЯ ЗАПУСКА сервиса: «что и как запускать».
// Откуда берётся: из файла services/club.json на машине контроллера (секция "launch").
// Куда уходит: контроллер вкладывает её в каждый запрос на запуск реплики → агент.
// Именно так выполняется условие задания «конфигурации не хранятся на ВМ агента,
// он их получает через запрос на запуск сервиса».
type LaunchConfig struct {
	// Имя бинарника (артефакта), который нужно запустить, например "club".
	// Агент скачивает его у контроллера по адресу /artifacts/club.
	// Тег `json:"artifact"` — как поле называется в JSON.
	Artifact string `json:"artifact"`
	// Аргументы командной строки для программы (у нас пустой список).
	Args []string `json:"args"`
	// Переменные окружения для реплики, например CLUB_NAME и WORK_MS.
	// map[string]string — словарь «имя → значение».
	Env map[string]string `json:"env"`
	// Путь проверки здоровья, например "/health". Контроллер дёргает его у каждой реплики.
	HealthPath string `json:"healthPath"`
}

// StartReplicaRequest — тело запроса POST /replicas «агент, запусти реплику».
// Создаётся в контроллере (reconcile.go → startReplica), разбирается в агенте (handlers.go).
type StartReplicaRequest struct {
	// Уникальный идентификатор реплики, его придумывает контроллер: "club-a1b2c3".
	ReplicaID string `json:"replicaId"`
	// Имя сервиса, которому принадлежит реплика ("club").
	Service string `json:"service"`
	// Конфигурация запуска (см. выше).
	Launch LaunchConfig `json:"launch"`
}

// ReplicaInfo — что агент знает об одной своей реплике.
// Агент отдаёт это контроллеру: в ответ на запуск и в списке GET /replicas.
type ReplicaInfo struct {
	ReplicaID string `json:"replicaId"`
	Service   string `json:"service"`
	// Порт, на котором слушает реплика. Агент выбирает свободный порт сам.
	Port int `json:"port"`
	// true — процесс жив; false — процесс завершился (упал или его убили).
	// По false контроллер понимает, что «СПП остановился», и поднимает замену.
	Running bool `json:"running"`
	// Когда реплика была запущена — из этого контроллер считает «время работы» (uptime).
	StartedAt time.Time `json:"startedAt"`
}

// AgentReport — полный ответ агента на GET /replicas: имя хоста + список реплик.
// Контроллер получает его каждые 2 секунды — это и есть service discovery и мониторинг хоста.
type AgentReport struct {
	HostName string        `json:"hostName"`
	Replicas []ReplicaInfo `json:"replicas"`
}

// RegisterHostRequest — тело запроса POST /hosts/register «контроллер, я новый агент».
// Передаём только порт: IP контроллер узнаёт сам — это адрес, с которого пришёл запрос.
type RegisterHostRequest struct {
	AgentPort string `json:"agentPort"`
}
