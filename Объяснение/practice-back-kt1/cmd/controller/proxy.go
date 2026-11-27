// ПРОКСИ + БАЛАНСИРОВЩИК. Клиенты знают только адрес контроллера (порт 8080),
// реплики снаружи недоступны. Контроллер принимает запрос и пересылает его одной из реплик.
package main

import (
	"errors"
	"net/http"
	"net/http/httputil" // готовый reverse proxy из стандартной библиотеки Go
	"net/url"
	"sort"
)

// handleProxy — обработчик маршрута "/api/{service}/{path...}" (main.go).
// Пример: GET /api/club/price?zone=vip&hours=5 → service="club", path="price".
func (cluster *Cluster) handleProxy(response http.ResponseWriter, request *http.Request) {
	serviceName := request.PathValue("service")

	// Выбрать реплику (и заодно посчитать запрос для автомасштабирования).
	replicaAddress, err := cluster.pickReplicaForRequest(serviceName)
	if err != nil {
		// Нет такого сервиса или нет ни одной живой реплики → 503 Service Unavailable.
		writeJSON(response, http.StatusServiceUnavailable, map[string]string{"error": err.Error()})
		return
	}

	// Куда пересылать: http://IP:порт реплики.
	target := &url.URL{Scheme: "http", Host: replicaAddress}
	proxy := httputil.NewSingleHostReverseProxy(target)

	// Убираем префикс /api/club: реплика ничего не знает о прокси и ждёт просто /price.
	// Параметры (?zone=vip&hours=5) хранятся отдельно в URL.RawQuery и пересылаются как есть.
	request.URL.Path = "/" + request.PathValue("path")
	request.URL.RawPath = ""
	// ServeHTTP: отправить запрос реплике, дождаться ответа и отдать его клиенту.
	proxy.ServeHTTP(response, request)
}

// pickReplicaForRequest — БАЛАНСИРОВКА ПО КРУГУ (round-robin) среди ЗДОРОВЫХ реплик.
func (cluster *Cluster) pickReplicaForRequest(serviceName string) (string, error) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	service, found := cluster.services[serviceName]
	if !found {
		return "", errors.New("нет такого сервиса: " + serviceName)
	}
	// +1 запрос — его прочитает autoscaler.go, чтобы посчитать нагрузку.
	service.RequestCounter++

	// Собираем ID здоровых реплик. Нездоровые и запускающиеся запросов не получают.
	healthyReplicaIDs := []string{}
	for replicaID, replica := range cluster.replicas {
		if replica.Service == serviceName && replica.IsHealthy {
			healthyReplicaIDs = append(healthyReplicaIDs, replicaID)
		}
	}
	if len(healthyReplicaIDs) == 0 {
		return "", errors.New("нет работающих реплик сервиса " + serviceName)
	}
	// Сортируем, чтобы порядок «круга» был стабильным (порядок map в Go случайный).
	sort.Strings(healthyReplicaIDs)

	// Остаток от деления: при 3 репликах счётчик 0,1,2,3,4,5 даёт индексы 0,1,2,0,1,2 — круг.
	chosenIndex := service.RoundRobinCounter % len(healthyReplicaIDs)
	service.RoundRobinCounter++

	chosenReplica := cluster.replicas[healthyReplicaIDs[chosenIndex]]
	return chosenReplica.Address, nil
}
