package main

import (
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
)

func (cluster *Cluster) handleProxy(response http.ResponseWriter, request *http.Request) {
	serviceName := request.PathValue("service")

	replicaAddress, err := cluster.pickReplicaForRequest(serviceName)
	if err != nil {
		writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}

	target := &url.URL{Scheme: "http", Host: replicaAddress}
	proxy := httputil.NewSingleHostReverseProxy(target)

	request.URL.Path = "/" + request.PathValue("path")
	request.URL.RawPath = ""
	proxy.ServeHTTP(response, request)
}

func (cluster *Cluster) pickReplicaForRequest(serviceName string) (string, error) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	service, found := cluster.services[serviceName]
	if !found {
		return "", errors.New("нет такого сервиса: " + serviceName)
	}
	service.RequestCounter++

	healthyReplicaIDs := []string{}
	for replicaID, replica := range cluster.replicas {
		if replica.Service == serviceName && replica.IsHealthy {
			healthyReplicaIDs = append(healthyReplicaIDs, replicaID)
		}
	}
	if len(healthyReplicaIDs) == 0 {
		return "", errors.New("нет работающих реплик сервиса " + serviceName)
	}
	sort.Strings(healthyReplicaIDs)

	chosenIndex := service.RoundRobinCounter % len(healthyReplicaIDs)
	service.RoundRobinCounter++

	chosenReplica := cluster.replicas[healthyReplicaIDs[chosenIndex]]
	return chosenReplica.Address, nil
}
