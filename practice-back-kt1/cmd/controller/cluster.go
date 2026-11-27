package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"sort"
	"sync"
	"time"
)

type Host struct {
	Address string
	Name    string
	IsUp    bool
}

type Replica struct {
	ID                 string
	Service            string
	HostAddress        string
	Address            string
	StartedAt          time.Time
	IsHealthy          bool
	FailedHealthChecks int
}

type Service struct {
	Config            ServiceConfig
	BaseReplicas      int
	ExtraReplicas     int
	RequestCounter    int
	RequestsPerSecond float64
	RoundRobinCounter int
}

type Event struct {
	Time    string `json:"time"`
	Message string `json:"message"`
}

type Cluster struct {
	mutex    sync.Mutex
	hosts    map[string]*Host
	replicas map[string]*Replica
	services map[string]*Service
	events   []Event
	agents   *AgentClient
}

const maxEventsToKeep = 30

func newCluster(serviceConfigs []ServiceConfig) *Cluster {
	cluster := &Cluster{
		hosts:    map[string]*Host{},
		replicas: map[string]*Replica{},
		services: map[string]*Service{},
		agents:   newAgentClient(),
	}
	for _, serviceConfig := range serviceConfigs {
		cluster.services[serviceConfig.Name] = &Service{
			Config:       serviceConfig,
			BaseReplicas: serviceConfig.BaseReplicas,
		}
	}
	return cluster
}

func (cluster *Cluster) addHost(address string) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	_, alreadyKnown := cluster.hosts[address]
	if alreadyKnown {
		return
	}
	cluster.hosts[address] = &Host{Address: address, Name: address}
	cluster.addEvent("добавлен хост %s", address)
}

func (cluster *Cluster) addEvent(format string, values ...any) {
	message := fmt.Sprintf(format, values...)
	log.Println(message)

	event := Event{Time: time.Now().Format("15:04:05"), Message: message}
	cluster.events = append(cluster.events, event)
	if len(cluster.events) > maxEventsToKeep {
		cluster.events = cluster.events[1:]
	}
}

func (cluster *Cluster) hostName(hostAddress string) string {
	host, found := cluster.hosts[hostAddress]
	if !found {
		return hostAddress
	}
	return host.Name
}

func (cluster *Cluster) sortedHostAddresses() []string {
	addresses := []string{}
	for address := range cluster.hosts {
		addresses = append(addresses, address)
	}
	sort.Strings(addresses)
	return addresses
}

func (cluster *Cluster) countReplicasOnEachWorkingHost() map[string]int {
	replicasOnHost := map[string]int{}
	for address, host := range cluster.hosts {
		if host.IsUp {
			replicasOnHost[address] = 0
		}
	}
	for _, replica := range cluster.replicas {
		_, hostIsWorking := replicasOnHost[replica.HostAddress]
		if hostIsWorking {
			replicasOnHost[replica.HostAddress]++
		}
	}
	return replicasOnHost
}

func (cluster *Cluster) countReplicasOfService(serviceName string) int {
	count := 0
	for _, replica := range cluster.replicas {
		if replica.Service == serviceName {
			count++
		}
	}
	return count
}

func (cluster *Cluster) countHealthyReplicasOfService(serviceName string) int {
	count := 0
	for _, replica := range cluster.replicas {
		if replica.Service == serviceName && replica.IsHealthy {
			count++
		}
	}
	return count
}

func hostIP(hostAddress string) string {
	ip, _, err := net.SplitHostPort(hostAddress)
	if err != nil {
		return hostAddress
	}
	return ip
}

func newReplicaID(serviceName string) string {
	randomBytes := make([]byte, 3)
	rand.Read(randomBytes)
	return serviceName + "-" + hex.EncodeToString(randomBytes)
}
