// Саморегистрация агента у контроллера.
// Сценарий «вводим в работу доп. хост»: ставим агента на новую ВМ → он сам сообщает
// контроллеру «я есть» → контроллер добавляет хост и начинает ставить на него реплики.
package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"practice-back-kt1/shared"
)

// registerAtControllerForever — бесконечный цикл: каждые 10 с отправлять POST /hosts/register.
// Почему не один раз: если контроллер в момент старта агента ещё не запущен или был
// перезапущен (и забыл хосты — он хранит их в памяти), повторная регистрация всё починит.
// Контроллер повторы игнорирует: хост с тем же адресом добавляется только один раз (cluster.go → addHost).
func registerAtControllerForever(controllerURL string, agentPort string) {
	client := http.Client{Timeout: 3 * time.Second}
	// Тело запроса одинаковое всегда, поэтому готовим его один раз: {"agentPort":"9000"}.
	body, _ := json.Marshal(shared.RegisterHostRequest{AgentPort: agentPort})

	for {
		// bytes.NewReader — тело нужно передать как «поток байтов».
		response, err := client.Post(controllerURL+"/hosts/register", "application/json", bytes.NewReader(body))
		if err != nil {
			log.Printf("контроллер недоступен: %v", err)
		} else {
			response.Body.Close()
		}
		time.Sleep(10 * time.Second)
	}
}
