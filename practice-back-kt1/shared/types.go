package shared

import "time"

type LaunchConfig struct {
	Artifact   string            `json:"artifact"`
	Args       []string          `json:"args"`
	Env        map[string]string `json:"env"`
	HealthPath string            `json:"healthPath"`
}

type StartReplicaRequest struct {
	ReplicaID string       `json:"replicaId"`
	Service   string       `json:"service"`
	Launch    LaunchConfig `json:"launch"`
}

type ReplicaInfo struct {
	ReplicaID string    `json:"replicaId"`
	Service   string    `json:"service"`
	Port      int       `json:"port"`
	Running   bool      `json:"running"`
	StartedAt time.Time `json:"startedAt"`
}

type AgentReport struct {
	HostName string        `json:"hostName"`
	Replicas []ReplicaInfo `json:"replicas"`
}

type RegisterHostRequest struct {
	AgentPort string `json:"agentPort"`
}
