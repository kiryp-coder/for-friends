// HTTP-обработчики агента: принимают запрос, достают данные, вызывают логику из agent.go
// и отправляют ответ. Отделены от логики, чтобы было видно: «здесь сеть, там дело».
package main

import (
	"encoding/json"
	"net/http"

	"practice-back-kt1/shared"
)

// GET /replicas — контроллер спрашивает «что у тебя запущено?» каждые 2 секунды
// (cmd/controller/agent_client.go → listReplicas).
func (agent *Agent) handleListReplicas(response http.ResponseWriter, request *http.Request) {
	report := shared.AgentReport{
		HostName: agent.hostName,
		Replicas: agent.listReplicas(),
	}
	writeJSON(response, http.StatusOK, report)
}

// POST /replicas — контроллер просит запустить реплику. В теле — StartReplicaRequest
// вместе с КОНФИГУРАЦИЕЙ ЗАПУСКА (агент её не хранит, получает каждый раз в запросе).
func (agent *Agent) handleStartReplica(response http.ResponseWriter, request *http.Request) {
	var startRequest shared.StartReplicaRequest
	// Decode разбирает JSON из тела запроса в структуру. &startRequest — «запиши сюда».
	err := json.NewDecoder(request.Body).Decode(&startRequest)
	// Проверка: JSON корректный и обязательные поля заполнены. Иначе — 400.
	if err != nil || startRequest.ReplicaID == "" || startRequest.Launch.Artifact == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "неверный запрос на запуск"})
		return
	}

	replicaInfo, err := agent.startReplica(startRequest)
	if err != nil {
		// Например, не удалось скачать бинарник — 500, контроллер запишет событие «не удалось запустить».
		writeJSON(response, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// 201 Created — «создано». Контроллер проверяет именно этот код.
	writeJSON(response, http.StatusCreated, replicaInfo)
}

// DELETE /replicas/{id} — удалить реплику.
func (agent *Agent) handleStopReplica(response http.ResponseWriter, request *http.Request) {
	// PathValue("id") достаёт кусок пути, который в маршруте обозначен {id}.
	replicaID := request.PathValue("id")
	wasFound := agent.stopReplica(replicaID)
	if !wasFound {
		writeJSON(response, http.StatusNotFound, map[string]string{"error": "реплика не найдена"})
		return
	}
	writeJSON(response, http.StatusOK, map[string]string{"stopped": replicaID})
}

// writeJSON — та же вспомогательная функция, что в клубе: код ответа + JSON.
// any — «значение любого типа».
func writeJSON(response http.ResponseWriter, statusCode int, data any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(statusCode)
	json.NewEncoder(response).Encode(data)
}
