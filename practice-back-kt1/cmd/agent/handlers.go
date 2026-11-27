package main

import (
	"encoding/json"
	"net/http"

	"practice-back-kt1/shared"
)

func (agent *Agent) handleListReplicas(response http.ResponseWriter, request *http.Request) {
	report := shared.AgentReport{
		HostName: agent.hostName,
		Replicas: agent.listReplicas(),
	}
	writeJSON(response, http.StatusOK, report)
}

func (agent *Agent) handleStartReplica(response http.ResponseWriter, request *http.Request) {
	var startRequest shared.StartReplicaRequest
	err := json.NewDecoder(request.Body).Decode(&startRequest)
	if err != nil || startRequest.ReplicaID == "" || startRequest.Launch.Artifact == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "неверный запрос на запуск"})
		return
	}

	replicaInfo, err := agent.startReplica(startRequest)
	if err != nil {
		writeJSON(response, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(response, http.StatusCreated, replicaInfo)
}

func (agent *Agent) handleStopReplica(response http.ResponseWriter, request *http.Request) {
	replicaID := request.PathValue("id")
	wasFound := agent.stopReplica(replicaID)
	if !wasFound {
		writeJSON(response, http.StatusNotFound, map[string]string{"error": "реплика не найдена"})
		return
	}
	writeJSON(response, http.StatusOK, map[string]string{"stopped": replicaID})
}

func writeJSON(response http.ResponseWriter, statusCode int, data any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(statusCode)
	json.NewEncoder(response).Encode(data)
}
