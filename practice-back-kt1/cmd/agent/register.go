package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"practice-back-kt1/shared"
)

func registerAtControllerForever(controllerURL string, agentPort string) {
	client := http.Client{Timeout: 3 * time.Second}
	body, _ := json.Marshal(shared.RegisterHostRequest{AgentPort: agentPort})

	for {
		response, err := client.Post(controllerURL+"/hosts/register", "application/json", bytes.NewReader(body))
		if err != nil {
			log.Printf("контроллер недоступен: %v", err)
		} else {
			response.Body.Close()
		}
		time.Sleep(10 * time.Second)
	}
}
