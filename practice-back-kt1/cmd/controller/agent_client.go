package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"practice-back-kt1/shared"
)

type AgentClient struct {
	quickClient http.Client
	slowClient  http.Client
}

func newAgentClient() *AgentClient {
	return &AgentClient{
		quickClient: http.Client{Timeout: 2 * time.Second},
		slowClient:  http.Client{Timeout: 60 * time.Second},
	}
}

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

func (client *AgentClient) startReplica(hostAddress string, startRequest shared.StartReplicaRequest) (shared.ReplicaInfo, error) {
	var replicaInfo shared.ReplicaInfo

	body, _ := json.Marshal(startRequest)
	response, err := client.slowClient.Post("http://"+hostAddress+"/replicas", "application/json", bytes.NewReader(body))
	if err != nil {
		return replicaInfo, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusCreated {
		return replicaInfo, fmt.Errorf("агент ответил кодом %d", response.StatusCode)
	}
	err = json.NewDecoder(response.Body).Decode(&replicaInfo)
	return replicaInfo, err
}

func (client *AgentClient) stopReplica(hostAddress string, replicaID string) error {
	request, _ := http.NewRequest(http.MethodDelete, "http://"+hostAddress+"/replicas/"+replicaID, nil)
	response, err := client.quickClient.Do(request)
	if err != nil {
		return err
	}
	response.Body.Close()
	return nil
}

func (client *AgentClient) isReplicaHealthy(replicaAddress string, healthPath string) bool {
	healthClient := http.Client{Timeout: 1 * time.Second}
	response, err := healthClient.Get("http://" + replicaAddress + healthPath)
	if err != nil {
		return false
	}
	response.Body.Close()
	return response.StatusCode == http.StatusOK
}
