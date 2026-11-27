package main

import (
	"strconv"
	"time"

	"practice-back-kt1/shared"
)

const failedChecksBeforeRestart = 3

func (cluster *Cluster) runReconcileLoop(interval time.Duration) {
	for {
		cluster.reconcileOnce()
		time.Sleep(interval)
	}
}

func (cluster *Cluster) reconcileOnce() {
	cluster.refreshAllHosts()
	cluster.checkHealthOfAllReplicas()
	for _, serviceName := range cluster.serviceNames() {
		cluster.adjustReplicaCount(serviceName)
	}
	cluster.rebalanceHosts()
}

func (cluster *Cluster) refreshAllHosts() {
	cluster.mutex.Lock()
	hostAddresses := cluster.sortedHostAddresses()
	cluster.mutex.Unlock()

	for _, hostAddress := range hostAddresses {
		report, err := cluster.agents.listReplicas(hostAddress)
		if err != nil {
			cluster.markHostDown(hostAddress)
			continue
		}

		stoppedReplicaIDs := cluster.applyHostReport(hostAddress, report)
		for _, replicaID := range stoppedReplicaIDs {
			cluster.agents.stopReplica(hostAddress, replicaID)
		}
	}
}

func (cluster *Cluster) markHostDown(hostAddress string) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	host, found := cluster.hosts[hostAddress]
	if !found {
		return
	}
	if host.IsUp {
		host.IsUp = false
		cluster.addEvent("хост %s не отвечает", host.Name)
	}

	for replicaID, replica := range cluster.replicas {
		if replica.HostAddress == hostAddress {
			delete(cluster.replicas, replicaID)
			cluster.addEvent("реплика %s потеряна вместе с хостом %s", replicaID, host.Name)
		}
	}
}

func (cluster *Cluster) applyHostReport(hostAddress string, report shared.AgentReport) []string {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	host, found := cluster.hosts[hostAddress]
	if !found {
		return []string{}
	}
	host.Name = report.HostName
	if !host.IsUp {
		host.IsUp = true
		cluster.addEvent("хост %s (%s) на связи", host.Name, hostAddress)
	}
	cluster.forgetOldAddressOfHost(host)

	replicaIsOnAgent := map[string]bool{}
	stoppedReplicaIDs := []string{}

	for _, replicaInfo := range report.Replicas {
		replicaID := replicaInfo.ReplicaID
		replicaIsOnAgent[replicaID] = true
		_, isKnown := cluster.replicas[replicaID]

		if !replicaInfo.Running {
			stoppedReplicaIDs = append(stoppedReplicaIDs, replicaID)
			if isKnown {
				delete(cluster.replicas, replicaID)
				cluster.addEvent("реплика %s на хосте %s остановилась", replicaID, host.Name)
			}
			continue
		}

		_, serviceIsKnown := cluster.services[replicaInfo.Service]
		if !isKnown && serviceIsKnown {
			cluster.replicas[replicaID] = &Replica{
				ID:          replicaID,
				Service:     replicaInfo.Service,
				HostAddress: hostAddress,
				Address:     hostIP(hostAddress) + ":" + strconv.Itoa(replicaInfo.Port),
				StartedAt:   replicaInfo.StartedAt,
			}
			cluster.addEvent("найдена работающая реплика %s на хосте %s", replicaID, host.Name)
		}
	}

	for replicaID, replica := range cluster.replicas {
		if replica.HostAddress == hostAddress && !replicaIsOnAgent[replicaID] {
			delete(cluster.replicas, replicaID)
			cluster.addEvent("реплика %s пропала с хоста %s", replicaID, host.Name)
		}
	}

	return stoppedReplicaIDs
}

func (cluster *Cluster) forgetOldAddressOfHost(host *Host) {
	for oldAddress, oldHost := range cluster.hosts {
		if oldAddress != host.Address && oldHost.Name == host.Name && !oldHost.IsUp {
			delete(cluster.hosts, oldAddress)
			cluster.addEvent("хост %s сменил адрес: %s -> %s", host.Name, oldAddress, host.Address)
		}
	}
}

func (cluster *Cluster) checkHealthOfAllReplicas() {
	cluster.mutex.Lock()
	replicasToCheck := []Replica{}
	for _, replica := range cluster.replicas {
		replicasToCheck = append(replicasToCheck, *replica)
	}
	cluster.mutex.Unlock()

	for _, replica := range replicasToCheck {
		healthPath := cluster.services[replica.Service].Config.Launch.HealthPath
		isHealthy := cluster.agents.isReplicaHealthy(replica.Address, healthPath)

		needsRestart := cluster.saveHealthResult(replica.ID, isHealthy)
		if needsRestart {
			cluster.stopReplica(replica, "не отвечает на проверку здоровья")
		}
	}
}

func (cluster *Cluster) saveHealthResult(replicaID string, isHealthy bool) bool {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	replica, found := cluster.replicas[replicaID]
	if !found {
		return false
	}

	if isHealthy {
		replica.IsHealthy = true
		replica.FailedHealthChecks = 0
		return false
	}

	replica.IsHealthy = false
	replica.FailedHealthChecks++
	return replica.FailedHealthChecks >= failedChecksBeforeRestart
}

func (cluster *Cluster) adjustReplicaCount(serviceName string) {
	cluster.mutex.Lock()
	service := cluster.services[serviceName]
	desiredCount := service.BaseReplicas + service.ExtraReplicas
	currentCount := cluster.countReplicasOfService(serviceName)
	cluster.mutex.Unlock()

	for currentCount < desiredCount {
		hostAddress, found := cluster.findLeastLoadedHost()
		if !found {
			return
		}
		err := cluster.startReplica(serviceName, hostAddress)
		if err != nil {
			return
		}
		currentCount++
	}

	for currentCount > desiredCount {
		replica, found := cluster.findReplicaOnMostLoadedHost(serviceName)
		if !found {
			return
		}
		cluster.stopReplica(replica, "нужно меньше реплик")
		currentCount--
	}
}

func (cluster *Cluster) rebalanceHosts() {
	cluster.mutex.Lock()
	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	cluster.mutex.Unlock()

	fullestHost := ""
	emptiestHost := ""
	for hostAddress, count := range replicasOnHost {
		if fullestHost == "" || count > replicasOnHost[fullestHost] {
			fullestHost = hostAddress
		}
		if emptiestHost == "" || count < replicasOnHost[emptiestHost] {
			emptiestHost = hostAddress
		}
	}

	difference := replicasOnHost[fullestHost] - replicasOnHost[emptiestHost]
	if difference < 2 {
		return
	}

	replicaToMove, found := cluster.findAnyReplicaOnHost(fullestHost)
	if !found {
		return
	}

	err := cluster.startReplica(replicaToMove.Service, emptiestHost)
	if err != nil {
		return
	}
	cluster.stopReplica(replicaToMove, "перенесена на менее загруженный хост")
}

func (cluster *Cluster) startReplica(serviceName string, hostAddress string) error {
	cluster.mutex.Lock()
	launchConfig := cluster.services[serviceName].Config.Launch
	cluster.mutex.Unlock()

	startRequest := shared.StartReplicaRequest{
		ReplicaID: newReplicaID(serviceName),
		Service:   serviceName,
		Launch:    launchConfig,
	}

	replicaInfo, err := cluster.agents.startReplica(hostAddress, startRequest)

	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	if err != nil {
		cluster.addEvent("не удалось запустить реплику на хосте %s: %v", cluster.hostName(hostAddress), err)
		return err
	}

	cluster.replicas[startRequest.ReplicaID] = &Replica{
		ID:          startRequest.ReplicaID,
		Service:     serviceName,
		HostAddress: hostAddress,
		Address:     hostIP(hostAddress) + ":" + strconv.Itoa(replicaInfo.Port),
		StartedAt:   replicaInfo.StartedAt,
	}
	cluster.addEvent("запущена реплика %s на хосте %s", startRequest.ReplicaID, cluster.hostName(hostAddress))
	return nil
}

func (cluster *Cluster) stopReplica(replica Replica, reason string) {
	cluster.agents.stopReplica(replica.HostAddress, replica.ID)

	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	delete(cluster.replicas, replica.ID)
	cluster.addEvent("остановлена реплика %s на хосте %s: %s", replica.ID, cluster.hostName(replica.HostAddress), reason)
}

func (cluster *Cluster) findLeastLoadedHost() (string, bool) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	bestHost := ""
	for _, hostAddress := range cluster.sortedHostAddresses() {
		count, hostIsWorking := replicasOnHost[hostAddress]
		if !hostIsWorking {
			continue
		}
		if bestHost == "" || count < replicasOnHost[bestHost] {
			bestHost = hostAddress
		}
	}
	return bestHost, bestHost != ""
}

func (cluster *Cluster) findReplicaOnMostLoadedHost(serviceName string) (Replica, bool) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	replicasOnHost := cluster.countReplicasOnEachWorkingHost()
	var bestReplica *Replica
	for _, replica := range cluster.replicas {
		if replica.Service != serviceName {
			continue
		}
		if bestReplica == nil || replicasOnHost[replica.HostAddress] > replicasOnHost[bestReplica.HostAddress] {
			bestReplica = replica
		}
	}

	if bestReplica == nil {
		return Replica{}, false
	}
	return *bestReplica, true
}

func (cluster *Cluster) findAnyReplicaOnHost(hostAddress string) (Replica, bool) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	for _, replica := range cluster.replicas {
		if replica.HostAddress == hostAddress {
			return *replica, true
		}
	}
	return Replica{}, false
}

func (cluster *Cluster) serviceNames() []string {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	names := []string{}
	for name := range cluster.services {
		names = append(names, name)
	}
	return names
}
