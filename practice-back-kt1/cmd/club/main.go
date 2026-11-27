package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

var replicaID = readEnv("REPLICA_ID", "local")
var hostName = readEnv("HOST_NAME", "localhost")
var clubName = readEnv("CLUB_NAME", "Компьютерный клуб")
var workDuration = time.Duration(readNumberEnv("WORK_MS", 30)) * time.Millisecond

func main() {
	port := readEnv("PORT", "8000")

	router := http.NewServeMux()
	router.HandleFunc("GET /health", handleHealth)
	router.HandleFunc("GET /{$}", handleClubInfo)
	router.HandleFunc("GET /tariffs", handleTariffs)
	router.HandleFunc("GET /computers", handleComputers)
	router.HandleFunc("GET /price", handlePrice)

	log.Printf("реплика %s клуба «%s» слушает порт %s", replicaID, clubName, port)
	log.Fatal(http.ListenAndServe(":"+port, router))
}

func handleHealth(response http.ResponseWriter, request *http.Request) {
	writeJSON(response, http.StatusOK, map[string]string{"status": "ok", "replicaId": replicaID})
}

func handleClubInfo(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	info := map[string]any{
		"club":      clubName,
		"zones":     len(tariffs),
		"computers": len(computers),
	}
	writeAnswer(response, http.StatusOK, info)
}

func handleTariffs(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	writeAnswer(response, http.StatusOK, tariffs)
}

func handleComputers(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	zone := request.URL.Query().Get("zone")
	if zone == "" {
		writeAnswer(response, http.StatusOK, computers)
		return
	}
	writeAnswer(response, http.StatusOK, computersInZone(zone))
}

func handlePrice(response http.ResponseWriter, request *http.Request) {
	imitateWork()
	zone := request.URL.Query().Get("zone")
	hours, err := strconv.Atoi(request.URL.Query().Get("hours"))
	if err != nil || hours < 1 || hours > 24 {
		writeAnswer(response, http.StatusBadRequest, "hours должно быть числом от 1 до 24")
		return
	}

	price, found := calculatePrice(zone, hours)
	if !found {
		writeAnswer(response, http.StatusBadRequest, "нет такой зоны: "+zone)
		return
	}
	writeAnswer(response, http.StatusOK, price)
}

func imitateWork() {
	time.Sleep(workDuration)
}

func writeAnswer(response http.ResponseWriter, statusCode int, data any) {
	answer := map[string]any{
		"replicaId": replicaID,
		"host":      hostName,
		"data":      data,
	}
	writeJSON(response, statusCode, answer)
}

func writeJSON(response http.ResponseWriter, statusCode int, data any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(statusCode)
	json.NewEncoder(response).Encode(data)
}

func readEnv(name string, defaultValue string) string {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue
	}
	return value
}

func readNumberEnv(name string, defaultValue int) int {
	number, err := strconv.Atoi(os.Getenv(name))
	if err != nil {
		return defaultValue
	}
	return number
}
