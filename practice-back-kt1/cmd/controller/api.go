package main

import (
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"

	"practice-back-kt1/shared"
)

type ScaleRequest struct {
	Replicas int `json:"replicas"`
}

type AddHostRequest struct {
	Address string `json:"address"`
}

func (cluster *Cluster) handleScale(response http.ResponseWriter, request *http.Request) {
	serviceName := request.PathValue("name")

	var scaleRequest ScaleRequest
	err := json.NewDecoder(request.Body).Decode(&scaleRequest)
	if err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "ожидается JSON вида {\"replicas\": 3}"})
		return
	}

	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	service, found := cluster.services[serviceName]
	if !found {
		writeJSON(response, http.StatusNotFound, map[string]string{"error": "нет такого сервиса: " + serviceName})
		return
	}
	if scaleRequest.Replicas < 0 || scaleRequest.Replicas > service.Config.MaxReplicas {
		writeJSON(response, http.StatusBadRequest, map[string]any{"error": "недопустимое число реплик", "maxReplicas": service.Config.MaxReplicas})
		return
	}

	service.BaseReplicas = scaleRequest.Replicas
	service.ExtraReplicas = 0
	cluster.addEvent("%s: получен запрос на %d реплик", serviceName, scaleRequest.Replicas)

	writeJSON(response, http.StatusOK, map[string]any{"service": serviceName, "desiredReplicas": scaleRequest.Replicas})
}

func (cluster *Cluster) handleAddHost(response http.ResponseWriter, request *http.Request) {
	var addHostRequest AddHostRequest
	err := json.NewDecoder(request.Body).Decode(&addHostRequest)
	if err != nil || addHostRequest.Address == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "ожидается JSON вида {\"address\": \"10.0.0.5:9000\"}"})
		return
	}

	cluster.addHost(addHostRequest.Address)
	writeJSON(response, http.StatusOK, map[string]string{"added": addHostRequest.Address})
}

func (cluster *Cluster) handleRegisterHost(response http.ResponseWriter, request *http.Request) {
	var registerRequest shared.RegisterHostRequest
	err := json.NewDecoder(request.Body).Decode(&registerRequest)
	if err != nil || registerRequest.AgentPort == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "не указан порт агента"})
		return
	}

	agentIP, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "не удалось определить адрес агента"})
		return
	}

	hostAddress := net.JoinHostPort(agentIP, registerRequest.AgentPort)
	cluster.addHost(hostAddress)
	writeJSON(response, http.StatusOK, map[string]string{"registered": hostAddress})
}

func newArtifactsHandler(artifactsDirectory string) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		artifactName := request.PathValue("name")
		if artifactName != filepath.Base(artifactName) {
			writeJSON(response, http.StatusBadRequest, map[string]string{"error": "неверное имя файла"})
			return
		}
		http.ServeFile(response, request, filepath.Join(artifactsDirectory, artifactName))
	}
}

func writeJSON(response http.ResponseWriter, statusCode int, data any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(statusCode)
	encoder := json.NewEncoder(response)
	encoder.SetIndent("", "  ")
	encoder.Encode(data)
}
