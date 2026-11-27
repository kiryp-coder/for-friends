package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	agentPort := readEnv("AGENT_PORT", "9000")
	controllerURL := readEnv("CONTROLLER_URL", "http://127.0.0.1:8080")
	workDirectory := readEnv("AGENT_WORK_DIR", "agent-data")
	hostName, _ := os.Hostname()

	agent := newAgent(controllerURL, workDirectory, hostName)

	router := http.NewServeMux()
	router.HandleFunc("GET /replicas", agent.handleListReplicas)
	router.HandleFunc("POST /replicas", agent.handleStartReplica)
	router.HandleFunc("DELETE /replicas/{id}", agent.handleStopReplica)

	go registerAtControllerForever(controllerURL, agentPort)

	log.Printf("агент %s слушает порт %s, контроллер %s", hostName, agentPort, controllerURL)
	log.Fatal(http.ListenAndServe(":"+agentPort, router))
}

func readEnv(name string, defaultValue string) string {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue
	}
	return value
}
