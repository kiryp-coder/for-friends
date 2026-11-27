// СЕРВИС ПОЛЕЗНОЙ НАГРУЗКИ (СПП) — API компьютерного клуба.
// Это та программа, копии (реплики) которой контроллер запускает на хостах.
// Её никто не запускает руками: агент запускает её командой exec.Command (cmd/agent/agent.go)
// и передаёт настройки через переменные окружения.
// Каждый файл в папке cmd/club относится к одной программе — пакет main.
package main

import (
	"encoding/json" // превращать структуры Go в JSON для ответа
	"log"           // писать сообщения в журнал (их видно в journalctl на ВМ)
	"net/http"      // встроенный HTTP-сервер Go — никаких фреймворков не нужно
	"os"            // читать переменные окружения
	"strconv"       // превращать строку в число ("3" → 3)
	"time"          // time.Sleep для имитации работы
)

// Переменные уровня пакета: читаются один раз при старте программы.
// REPLICA_ID и HOST_NAME передаёт агент — так реплика знает «кто я и где я».
// Если запустить club вручную без агента — будут значения по умолчанию ("local", "localhost").
var replicaID = readEnv("REPLICA_ID", "local")
var hostName = readEnv("HOST_NAME", "localhost")

// CLUB_NAME приходит из services/club.json → launch.env → через агента → сюда.
var clubName = readEnv("CLUB_NAME", "Компьютерный клуб")

// WORK_MS — сколько миллисекунд «думать» над каждым запросом (у нас 30).
// Это и есть «эмуляция рабочей нагрузки» из задания: каждый запрос занимает реплику на 30 мс.
// time.Duration(...) * time.Millisecond — перевод числа в длительность.
var workDuration = time.Duration(readNumberEnv("WORK_MS", 30)) * time.Millisecond

func main() {
	// Порт тоже даёт агент: он заранее нашёл свободный порт на хосте.
	port := readEnv("PORT", "8000")

	// router (ServeMux) — «таблица маршрутов»: какой адрес какой функцией обрабатывать.
	// Запись "GET /tariffs" (Go 1.22+) означает: только метод GET и только путь /tariffs.
	router := http.NewServeMux()
	// /health — проверка здоровья. Контроллер дёргает её каждые 2 секунды.
	// Если убрать — контроллер будет считать реплику больной и через 3 проверки убьёт её.
	router.HandleFunc("GET /health", handleHealth)
	// "/{$}" — ровно корень "/", а не «всё подряд».
	router.HandleFunc("GET /{$}", handleClubInfo)
	router.HandleFunc("GET /tariffs", handleTariffs)
	router.HandleFunc("GET /computers", handleComputers)
	router.HandleFunc("GET /price", handlePrice)

	log.Printf("реплика %s клуба «%s» слушает порт %s", replicaID, clubName, port)
	// ListenAndServe запускает сервер и «висит» здесь, пока программа работает.
	// ":"+port — слушать на всех сетевых интерфейсах. Снаружи порт всё равно закрыт firewall'ом.
	// log.Fatal — если сервер не смог стартовать (порт занят), напечатать ошибку и выйти.
	log.Fatal(http.ListenAndServe(":"+port, router))
}

// handleHealth — отвечает «я жив». Работы не имитирует, чтобы проверка была быстрой.
// response — куда писать ответ, request — входящий запрос (здесь не нужен).
func handleHealth(response http.ResponseWriter, request *http.Request) {
	writeJSON(response, http.StatusOK, map[string]string{"status": "ok", "replicaId": replicaID})
}

// handleClubInfo — общая информация о клубе: название, сколько зон и компьютеров.
func handleClubInfo(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	// map[string]any — словарь, где значения могут быть любого типа (строка, число).
	info := map[string]any{
		"club":      clubName,
		"zones":     len(tariffs),   // tariffs и computers описаны в club.go
		"computers": len(computers), //
	}
	writeAnswer(response, http.StatusOK, info)
}

// handleTariffs — список тарифов (зон) клуба.
func handleTariffs(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	writeAnswer(response, http.StatusOK, tariffs)
}

// handleComputers — список компьютеров. Можно отфильтровать: /computers?zone=vip
func handleComputers(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	// Query().Get("zone") — значение параметра ?zone=... из адреса; если нет — пустая строка.
	zone := request.URL.Query().Get("zone")
	if zone == "" {
		writeAnswer(response, http.StatusOK, computers)
		return
	}
	writeAnswer(response, http.StatusOK, computersInZone(zone))
}

// handlePrice — расчёт стоимости: /price?zone=vip&hours=5
// Именно этот адрес «бомбит» генератор нагрузки crowd.
func handlePrice(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	zone := request.URL.Query().Get("zone")
	// Atoi = «ASCII to integer». Если в hours не число — err будет не nil.
	hours, err := strconv.Atoi(request.URL.Query().Get("hours"))
	// Проверка входных данных: часы — от 1 до 24. Иначе ответ 400 Bad Request.
	if err != nil || hours < 1 || hours > 24 {
		writeAnswer(response, http.StatusBadRequest, "hours должно быть числом от 1 до 24")
		return
	}

	// calculatePrice (club.go) возвращает цену и признак «зона найдена».
	price, found := calculatePrice(zone, hours)
	if !found {
		writeAnswer(response, http.StatusBadRequest, "нет такой зоны: "+zone)
		return
	}
	writeAnswer(response, http.StatusOK, price)
}

// imitateWork — «реплика занята обработкой». Без этого каждый запрос выполнялся бы
// за микросекунды, и нагрузка на реплику была бы незаметна.
func imitateWork() {
	time.Sleep(workDuration)
}

// writeAnswer — единый формат ответа клуба: КТО ответил (replicaId, host) + сами данные.
// Благодаря replicaId на демонстрации видно, что балансировщик раскидывает запросы по разным репликам.
func writeAnswer(response http.ResponseWriter, statusCode int, data any) {
	answer := map[string]any{
		"replicaId": replicaID,
		"host":      hostName,
		"data":      data,
	}
	writeJSON(response, statusCode, answer)
}

// writeJSON — записать в ответ HTTP-код и данные в формате JSON.
func writeJSON(response http.ResponseWriter, statusCode int, data any) {
	// Заголовок говорит клиенту: «внутри JSON в кодировке UTF-8» (чтобы русский текст не ломался).
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	// Код ответа: 200 OK, 400 Bad Request и т.д. Ставится ДО записи тела.
	response.WriteHeader(statusCode)
	// Encoder превращает data в JSON и сразу пишет в ответ.
	json.NewEncoder(response).Encode(data)
}

// readEnv — прочитать переменную окружения; если её нет — вернуть значение по умолчанию.
func readEnv(name string, defaultValue string) string {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue
	}
	return value
}

// readNumberEnv — то же самое, но для чисел. Если там не число — значение по умолчанию.
func readNumberEnv(name string, defaultValue int) int {
	number, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return defaultValue
	}
	return number
}
