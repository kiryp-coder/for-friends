// КАРТА СОСТОЯНИЯ КЛАСТЕРА (КСК) — ручка GET /status из задания.
// «Видим количество поднятых сервисов и их состояние в формате json, где указывается
// уникальный идентификатор реплики, время работы».
// Здесь описаны структуры ответа и сборка ответа из состояния кластера.
package main

import (
	"net/http"
	"sort"
	"time"
)

// ServiceStatus — сводка по сервису.
type ServiceStatus struct {
	Name              string  `json:"name"`
	BaseReplicas      int     `json:"baseReplicas"`         // задано конфигом/ручным запросом
	ExtraReplicas     int     `json:"extraReplicasForLoad"` // добавлено автомасштабированием
	DesiredReplicas   int     `json:"desiredReplicas"`      // сколько НУЖНО = база + под нагрузку
	RunningReplicas   int     `json:"runningReplicas"`      // сколько числится сейчас
	HealthyReplicas   int     `json:"healthyReplicas"`      // сколько из них прошли /health
	MaxReplicas       int     `json:"maxReplicas"`
	RequestsPerSecond float64 `json:"requestsPerSecond"` // нагрузка за последний замер
}

// HostStatus — сводка по хосту.
type HostStatus struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	State    string `json:"state"` // "up" или "down"
	Replicas int    `json:"replicas"`
}

// ReplicaStatus — одна реплика: ID, где работает, состояние, время работы.
type ReplicaStatus struct {
	ID            string    `json:"id"`
	Service       string    `json:"service"`
	Host          string    `json:"host"`
	Address       string    `json:"address"`
	State         string    `json:"state"` // healthy / starting / unhealthy
	StartedAt     time.Time `json:"startedAt"`
	Uptime        string    `json:"uptime"`        // «1m20s» — для людей
	UptimeSeconds int       `json:"uptimeSeconds"` // 80 — для программ
}

// ClusterStatus — весь ответ /status целиком.
type ClusterStatus struct {
	Services []ServiceStatus `json:"services"`
	Hosts    []HostStatus    `json:"hosts"`
	Replicas []ReplicaStatus `json:"replicas"`
	Events   []Event         `json:"events"` // журнал: что и почему сделал кластер
}

// handleStatus — обработчик GET /status.
func (cluster *Cluster) handleStatus(response http.ResponseWriter, request *http.Request) {
	writeJSON(response, http.StatusOK, cluster.buildStatus())
}

// buildStatus — собрать снимок состояния. Всё под одним замком, чтобы снимок был цельным
// (не получилось так, что хосты посчитаны до запуска реплики, а реплики — после).
func (cluster *Cluster) buildStatus() ClusterStatus {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	status := ClusterStatus{
		Services: cluster.buildServicesStatus(),
		Hosts:    cluster.buildHostsStatus(),
		Replicas: cluster.buildReplicasStatus(),
		Events:   []Event{},
	}

	// События храним «старые первыми», а показываем «новые первыми» — обходим с конца.
	for index := len(cluster.events) - 1; index >= 0; index-- {
		status.Events = append(status.Events, cluster.events[index])
	}
	return status
}

// buildServicesStatus — сводка по каждому сервису. Под замком.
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

// buildHostsStatus — список хостов по алфавиту адресов. Под замком.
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
			Replicas: replicasOnHost[address], // у down-хоста в map нет записи → 0
		})
	}
	return result
}

// buildReplicasStatus — список реплик, отсортированный по хосту и ID. Под замком.
func (cluster *Cluster) buildReplicasStatus() []ReplicaStatus {
	result := []ReplicaStatus{}
	for _, replica := range cluster.replicas {
		// time.Since — сколько прошло с запуска; Round — округлить до секунд.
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

	// sort.Slice — сортировка с нашим правилом сравнения: сначала по хосту, потом по ID.
	// Иначе порядок реплик менялся бы при каждом обновлении (map в Go случайный).
	sort.Slice(result, func(first int, second int) bool {
		if result[first].Host != result[second].Host {
			return result[first].Host < result[second].Host
		}
		return result[first].ID < result[second].ID
	})
	return result
}

// replicaState — понятное слово вместо двух полей.
func replicaState(replica *Replica) string {
	if replica.IsHealthy {
		return "healthy" // отвечает на /health, получает запросы
	}
	if replica.FailedHealthChecks == 0 {
		return "starting" // только запущена, ещё не проверялась
	}
	return "unhealthy" // проверку провалила; после 3 провалов будет перезапущена
}
