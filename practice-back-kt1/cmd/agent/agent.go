package main

import (
	"log"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"practice-back-kt1/shared"
)

type runningReplica struct {
	info    shared.ReplicaInfo
	process *exec.Cmd
}

type Agent struct {
	mutex         sync.Mutex
	downloadMutex sync.Mutex
	replicas      map[string]*runningReplica
	controllerURL string
	workDirectory string
	hostName      string
}

func newAgent(controllerURL string, workDirectory string, hostName string) *Agent {
	return &Agent{
		replicas:      map[string]*runningReplica{},
		controllerURL: controllerURL,
		workDirectory: workDirectory,
		hostName:      hostName,
	}
}

func (agent *Agent) startReplica(request shared.StartReplicaRequest) (shared.ReplicaInfo, error) {
	binaryPath, err := agent.downloadArtifact(request.Launch.Artifact)
	if err != nil {
		return shared.ReplicaInfo{}, err
	}

	port, err := findFreePort()
	if err != nil {
		return shared.ReplicaInfo{}, err
	}

	process := exec.Command(binaryPath, request.Launch.Args...)
	process.Env = os.Environ()
	process.Env = append(process.Env, "PORT="+strconv.Itoa(port))
	process.Env = append(process.Env, "REPLICA_ID="+request.ReplicaID)
	process.Env = append(process.Env, "HOST_NAME="+agent.hostName)
	for name, value := range request.Launch.Env {
		process.Env = append(process.Env, name+"="+value)
	}
	process.Stdout = os.Stdout
	process.Stderr = os.Stderr

	err = process.Start()
	if err != nil {
		return shared.ReplicaInfo{}, err
	}

	replica := &runningReplica{
		info: shared.ReplicaInfo{
			ReplicaID: request.ReplicaID,
			Service:   request.Service,
			Port:      port,
			Running:   true,
			StartedAt: time.Now(),
		},
		process: process,
	}

	agent.mutex.Lock()
	agent.replicas[request.ReplicaID] = replica
	agent.mutex.Unlock()

	go agent.waitUntilReplicaExits(replica)

	log.Printf("запущена реплика %s на порту %d", request.ReplicaID, port)
	return replica.info, nil
}

func (agent *Agent) waitUntilReplicaExits(replica *runningReplica) {
	replica.process.Wait()

	agent.mutex.Lock()
	replica.info.Running = false
	agent.mutex.Unlock()

	log.Printf("реплика %s завершилась", replica.info.ReplicaID)
}

func (agent *Agent) stopReplica(replicaID string) bool {
	agent.mutex.Lock()
	replica, found := agent.replicas[replicaID]
	isRunning := found && replica.info.Running
	delete(agent.replicas, replicaID)
	agent.mutex.Unlock()

	if !found {
		return false
	}

	if isRunning {
		replica.process.Process.Kill()
	}
	log.Printf("реплика %s удалена", replicaID)
	return true
}

func (agent *Agent) listReplicas() []shared.ReplicaInfo {
	agent.mutex.Lock()
	defer agent.mutex.Unlock()

	result := []shared.ReplicaInfo{}
	for _, replica := range agent.replicas {
		result = append(result, replica.info)
	}
	return result
}

func findFreePort() (int, error) {
	listener, err := net.Listen("tcp", ":0")
	if err != nil {
		return 0, err
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	return port, nil
}
