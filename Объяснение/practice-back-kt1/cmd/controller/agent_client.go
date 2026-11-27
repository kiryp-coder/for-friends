// «Телефон» контроллера: все HTTP-запросы, которые контроллер отправляет агентам и репликам.
// Собраны в одном месте, чтобы логика кластера (reconcile.go) не была забита сетевыми деталями.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"practice-back-kt1/shared"
)

// AgentClient — два HTTP-клиента с разными таймаутами.
type AgentClient struct {
	// Быстрый (2 с) — для опроса и удаления. Если агент не ответил за 2 с — считаем хост недоступным.
	// Без таймаута выключенная ВМ «подвесила» бы контроллер надолго.
	quickClient http.Client
	// Медленный (60 с) — для запуска: агенту может понадобиться скачать бинарник.
	slowClient http.Client
}

func newAgentClient() *AgentClient {
	return &AgentClient{
		quickClient: http.Client{Timeout: 2 * time.Second},
		slowClient:  http.Client{Timeout: 60 * time.Second},
	}
}

// listReplicas — GET http://<агент>/replicas. Ответ: имя хоста + список его реплик.
// Ошибка (таймаут, отказ соединения) → reconcile.go пометит хост как down.
func (client *AgentClient) listReplicas(hostAddress string) (shared.AgentReport, error) {
	var report shared.AgentReport

	response, err := client.quickClient.Get("http://" + hostAddress + "/replicas")
	if err != nil {
		return report, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return report, fmt.Errorf("агент ответил кодом %d", response.StatusCode)
	}
	err = json.NewDecoder(response.Body).Decode(&report)
	return report, err
}

// startReplica — POST http://<агент>/replicas с конфигурацией запуска в теле.
// Возвращает информацию о реплике (главное — порт).
func (client *AgentClient) startReplica(hostAddress string, startRequest shared.StartReplicaRequest) (shared.ReplicaInfo, error) {
	var replicaInfo shared.ReplicaInfo

	// Marshal — структура → JSON-байты.
	body, _ := json.Marshal(startRequest)
	response, err := client.slowClient.Post("http://"+hostAddress+"/replicas", "application/json", bytes.NewReader(body))
	if err != nil {
		return replicaInfo, err
	}
	defer response.Body.Close()

	// Агент при успехе отвечает 201 Created (cmd/agent/handlers.go).
	if response.StatusCode != http.StatusCreated {
		return replicaInfo, fmt.Errorf("агент ответил кодом %d", response.StatusCode)
	}
	err = json.NewDecoder(response.Body).Decode(&replicaInfo)
	return replicaInfo, err
}

// stopReplica — DELETE http://<агент>/replicas/<id>.
// У http.Client нет готового метода Delete, поэтому собираем запрос вручную через NewRequest.
func (client *AgentClient) stopReplica(hostAddress string, replicaID string) error {
	request, _ := http.NewRequest(http.MethodDelete, "http://"+hostAddress+"/replicas/"+replicaID, nil)
	response, err := client.quickClient.Do(request)
	if err != nil {
		return err
	}
	response.Body.Close()
	return nil
}

// isReplicaHealthy — HEALTH CHECK: GET http://<реплика><healthPath>, таймаут 1 с.
// true только если ответ пришёл и код 200.
func (client *AgentClient) isReplicaHealthy(replicaAddress string, healthPath string) bool {
	healthClient := http.Client{Timeout: 1 * time.Second}
	response, err := healthClient.Get("http://" + replicaAddress + healthPath)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}
