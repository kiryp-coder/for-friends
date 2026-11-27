package main

import (
	"net/http"
	"sort"
	"time"
)

type ServiceStatus struct {
	Name              string  `json:"name"`
	BaseReplicas      int     `json:"baseReplicas"`
	ExtraReplicas     int     `json:"extraReplicasForLoad"`
	DesiredReplicas   int     `json:"desiredReplicas"`
	RunningReplicas   int     `json:"runningReplicas"`
	HealthyReplicas   int     `json:"healthyReplicas"`
	MaxReplicas       int     `json:"maxReplicas"`
	RequestsPerSecond float64 `json:"requestsPerSecond"`
}

type HostStatus struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	State    string `json:"state"`
	Replicas int    `json:"replicas"`
}

type ReplicaStatus struct {
	ID            string    `json:"id"`
	Service       string    `json:"service"`
	Host          string    `json:"host"`
	Address       string    `json:"address"`
	State         string    `json:"state"`
	StartedAt     time.Time `json:"startedAt"`
	Uptime        string    `json:"uptime"`
	UptimeSeconds int       `json:"uptimeSeconds"`
}

type ClusterStatus struct {
	Services []ServiceStatus `json:"services"`
	Hosts    []HostStatus    `json:"hosts"`
	Replicas []ReplicaStatus `json:"replicas"`
	Events   []Event         `json:"events"`
}

func (cluster *Cluster) handleStatus(response http.ResponseWriter, request *http.Request) {
	writeJSON(response, http.StatusOK, cluster.buildStatus())
}

func (cluster *Cluster) buildStatus() ClusterStatus {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	status := ClusterStatus{
		Services: cluster.buildServicesStatus(),
		Hosts:    cluster.buildHostsStatus(),
		Replicas: cluster.buildReplicasStatus(),
		Events:   []Event{},
	}

	for index := len(cluster.events) - 1; index >= 0; index-- {
		status.Events = append(status.Events, cluster.events[index])
	}
	return status
}

func (cluster *Cluster) buildServicesStatus() []ServiceStatus {
	result := []ServiceStatus{}
	for name, service := range cluster.services {
		result = append(result, ServiceStatus{
			Name:              name,
			BaseReplicas:      service.BaseReplicas,
			ExtraReplicas:     service.ExtraReplicas,
			DesiredReplicas:   service.BaseReplicas + service.ExtraReplicas,
			RunningReplicas:   cluster.countReplicasOfService(name),
			HealthyReplicas:   cluster.countHealthyReplicasOfService(name),
			MaxReplicas:       service.Config.MaxReplicas,
			RequestsPerSecond: service.RequestsPerSecond,
		})
	}
	return result
}

func (cluster *Cluster) buildHostsStatus() []HostStatus {
	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	result := []HostStatus{}
	for _, address := range cluster.sortedHostAddresses() {
		host := cluster.hosts[address]
		state := "down"
		if host.IsUp {
			state = "up"
		}
		result = append(result, HostStatus{
			Name:     host.Name,
			Address:  address,
			State:    state,
			Replicas: replicasOnHost[address],
		})
	}
	return result
}

func (cluster *Cluster) buildReplicasStatus() []ReplicaStatus {
	result := []ReplicaStatus{}
	for _, replica := range cluster.replicas {
		uptime := time.Since(replica.StartedAt).Round(time.Second)
		result = append(result, ReplicaStatus{
			ID:            replica.ID,
			Service:       replica.Service,
			Host:          cluster.hostName(replica.HostAddress),
			Address:       replica.Address,
			State:         replicaState(replica),
			StartedAt:     replica.StartedAt,
			Uptime:        uptime.String(),
			UptimeSeconds: int(uptime.Seconds()),
		})
	}

	sort.Slice(result, func(first int, second int) bool {
		if result[first].Host != result[second].Host {
			return result[first].Host < result[second].Host
		}
		return result[first].ID < result[second].ID
	})
	return result
}

func replicaState(replica *Replica) string {
	if replica.IsHealthy {
		return "healthy"
	}
	if replica.FailedHealthChecks == 0 {
		return "starting"
	}
	return "unhealthy"
}
