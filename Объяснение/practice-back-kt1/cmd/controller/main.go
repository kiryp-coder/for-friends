// СЕРВИС-КОНТРОЛЛЕР (СК) — «мозг» кластера. Работает на vm1 как служба systemd.
// Совмещает роли из задания: proxy, service discovery, балансировщик, мониторинг,
// управление числом реплик и автомасштабирование.
// Файлы контроллера:
//   main.go         — запуск: чтение настроек, старт циклов, маршруты HTTP
//   config.go       — чтение controller.json и services/*.json
//   cluster.go      — состояние кластера в памяти (хосты, реплики, сервисы, события)
//   agent_client.go — как контроллер «звонит» агентам и репликам
//   reconcile.go    — главный цикл: привести кластер к нужному состоянию
//   autoscaler.go   — автомасштабирование по нагрузке
//   proxy.go        — прокси + балансировщик для клиентских запросов
//   status.go       — карта состояния кластера /status
//   api.go          — управляющие ручки (scale, hosts, artifacts)
package main

import (
	"flag" // разбор параметров командной строки (-config ...)
	"log"
	"net/http"
	"time"
)

func main() {
	// Параметр -config: путь к файлу настроек. На ВМ служба запускает
	// /opt/cluster/controller -config /opt/cluster/controller.json (см. controller.service).
	configPath := flag.String("config", "controller.json", "путь к файлу настроек контроллера")
	flag.Parse()

	// 1. Читаем настройки. Без них работать нельзя → log.Fatalf печатает ошибку и завершает программу.
	//    systemd (Restart=always) попробует перезапустить через 2 секунды.
	config, err := loadControllerConfig(*configPath)
	if err != nil {
		log.Fatalf("не удалось прочитать %s: %v", *configPath, err)
	}

	// 2. Читаем конфигурации сервисов (services/club.json).
	serviceConfigs, err := loadServiceConfigs(config.ServicesDirectory)
	if err != nil {
		log.Fatalf("не удалось прочитать конфигурации сервисов: %v", err)
	}

	// 3. Создаём состояние кластера (cluster.go) и добавляем ОБЪЯВЛЕННЫЕ хосты из конфига.
	cluster := newCluster(serviceConfigs)
	for _, hostAddress := range config.Hosts {
		cluster.addHost(hostAddress)
	}

	// 4. Запускаем два бесконечных цикла в фоне (горутины):
	//    - цикл согласования каждые 2 с (reconcile.go) — discovery, мониторинг, число реплик, балансировка хостов;
	//    - автомасштабирование каждые 5 с (autoscaler.go).
	//    Секунды из конфига переводим в time.Duration.
	go cluster.runReconcileLoop(time.Duration(config.CheckIntervalSeconds) * time.Second)
	go cluster.runAutoscaleLoop(time.Duration(config.AutoscaleIntervalSeconds) * time.Second)

	// 5. Маршруты HTTP. Порт 8080 — ЕДИНСТВЕННЫЙ, открытый снаружи.
	router := http.NewServeMux()
	router.HandleFunc("GET /status", cluster.handleStatus)                // карта состояния кластера
	router.HandleFunc("POST /services/{name}/scale", cluster.handleScale) // «хочу N реплик»
	router.HandleFunc("POST /hosts", cluster.handleAddHost)               // добавить хост вручную
	router.HandleFunc("POST /hosts/register", cluster.handleRegisterHost) // агент регистрируется сам
	// Отсюда агенты скачивают бинарники сервисов.
	router.HandleFunc("GET /artifacts/{name}", newArtifactsHandler(config.ArtifactsDirectory))
	// Прокси: всё, что начинается с /api/<сервис>/, пересылается в реплику этого сервиса.
	// {path...} — «весь остаток пути», например "price" из /api/club/price.
	router.HandleFunc("/api/{service}/{path...}", cluster.handleProxy)

	log.Printf("контроллер слушает %s", config.ListenAddress)
	log.Fatal(http.ListenAndServe(config.ListenAddress, router))
}
