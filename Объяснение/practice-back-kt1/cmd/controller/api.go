// Управляющие ручки контроллера: изменить число реплик, добавить хост, регистрация агента,
// раздача бинарников агентам.
package main

import (
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"

	"practice-back-kt1/shared"
)

// ScaleRequest — тело POST /services/{name}/scale: {"replicas": 5}
type ScaleRequest struct {
	Replicas int `json:"replicas"`
}

// AddHostRequest — тело POST /hosts: {"address": "10.0.0.5:9000"}
type AddHostRequest struct {
	Address string `json:"address"`
}

// handleScale — СЦЕНАРИИ «СК принимает запрос на увеличение/уменьшение кол-ва реплик».
// Здесь ничего не запускается! Только меняется ЖЕЛАЕМОЕ число.
// Реальные запуски/остановки сделает цикл согласования через ≤ 2 секунды (reconcile.go).
func (cluster *Cluster) handleScale(response http.ResponseWriter, request *http.Request) {
	serviceName := request.PathValue("name")

	var scaleRequest ScaleRequest
	err := json.NewDecoder(request.Body).Decode(&scaleRequest)
	if err != nil {
		// Пришёл не JSON → 400 и подсказка, как правильно.
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "ожидается JSON вида {\"replicas\": 3}"})
		return
	}

	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	service, found := cluster.services[serviceName]
	if !found {
		writeJSON(response, http.StatusNotFound, map[string]string{"error": "нет такого сервиса: " + serviceName})
		return
	}
	// Проверка границ: не меньше 0 и не больше maxReplicas из конфига.
	if scaleRequest.Replicas < 0 || scaleRequest.Replicas > service.Config.MaxReplicas {
		writeJSON(response, http.StatusBadRequest, map[string]any{"error": "недопустимое число реплик", "maxReplicas": service.Config.MaxReplicas})
		return
	}

	// Ручной запрос задаёт БАЗУ и сбрасывает добавки автомасштабирования —
	// человек явно сказал, сколько хочет, поэтому получится ровно это число.
	service.BaseReplicas = scaleRequest.Replicas
	service.ExtraReplicas = 0
	cluster.addEvent("%s: получен запрос на %d реплик", serviceName, scaleRequest.Replicas)

	writeJSON(response, http.StatusOK, map[string]any{"service": serviceName, "desiredReplicas": scaleRequest.Replicas})
}

// handleAddHost — ручное добавление хоста (запасной способ, если агент не может сам зарегистрироваться).
func (cluster *Cluster) handleAddHost(response http.ResponseWriter, request *http.Request) {
	var addHostRequest AddHostRequest
	err := json.NewDecoder(request.Body).Decode(&addHostRequest)
	if err != nil || addHostRequest.Address == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "ожидается JSON вида {\"address\": \"10.0.0.5:9000\"}"})
		return
	}

	cluster.addHost(addHostRequest.Address)
	writeJSON(response, http.StatusOK, map[string]string{"added": addHostRequest.Address})
}

// handleRegisterHost — СЦЕНАРИЙ «вводим в работу доп. хост с СА».
// Агент при старте и затем каждые 10 с шлёт сюда {"agentPort": "9000"} (cmd/agent/register.go).
func (cluster *Cluster) handleRegisterHost(response http.ResponseWriter, request *http.Request) {
	var registerRequest shared.RegisterHostRequest
	err := json.NewDecoder(request.Body).Decode(&registerRequest)
	if err != nil || registerRequest.AgentPort == "" {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "не указан порт агента"})
		return
	}

	// IP агента берём из адреса, С КОТОРОГО пришёл запрос (RemoteAddr = "172.26.134.29:51234").
	// Так агенту не нужно знать свой IP — это удобно, когда у ВМ несколько сетевых карт.
	agentIP, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		writeJSON(response, http.StatusBadRequest, map[string]string{"error": "не удалось определить адрес агента"})
		return
	}

	// JoinHostPort склеит "172.26.134.29" и "9000" в "172.26.134.29:9000".
	hostAddress := net.JoinHostPort(agentIP, registerRequest.AgentPort)
	// addHost сам проверит, что хост новый (повторные регистрации ничего не меняют).
	cluster.addHost(hostAddress)
	writeJSON(response, http.StatusOK, map[string]string{"registered": hostAddress})
}

// newArtifactsHandler — раздача бинарников сервисов: GET /artifacts/club.
// Функция возвращает функцию-обработчик, «запомнившую» папку artifactsDirectory
// (так называемое замыкание) — без глобальной переменной.
func newArtifactsHandler(artifactsDirectory string) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		artifactName := request.PathValue("name")
		// ЗАЩИТА: имя должно быть просто именем файла, без "../".
		// Иначе запросом /artifacts/..%2F..%2Fetc%2Fpasswd можно было бы скачать любой файл с сервера.
		if artifactName != filepath.Base(artifactName) {
			writeJSON(response, http.StatusBadRequest, map[string]string{"error": "неверное имя файла"})
			return
		}
		// ServeFile отдаёт файл целиком (или 404, если его нет).
		http.ServeFile(response, request, filepath.Join(artifactsDirectory, artifactName))
	}
}

// writeJSON — ответ в JSON. SetIndent — с отступами, чтобы /status было удобно читать глазами в браузере.
func writeJSON(response http.ResponseWriter, statusCode int, data any) {
	response.Header().Set("Content-Type", "application/json; charset=utf-8")
	response.WriteHeader(statusCode)
	encoder := json.NewEncoder(response)
	encoder.SetIndent("", "  ")
	encoder.Encode(data)
}
