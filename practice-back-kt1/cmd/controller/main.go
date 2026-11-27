package main

import (
	"flag"
	"log"
	"net/http"
	"time"
)

func main() {
	configPath := flag.String("config", "controller.json", "путь к файлу настроек контроллера")
	flag.Parse()

	config, err := loadControllerConfig(*configPath)
	if err != nil {
		log.Fatalf("не удалось прочитать %s: %v", *configPath, err)
	}

	serviceConfigs, err := loadServiceConfigs(config.ServicesDirectory)
	if err != nil {
		log.Fatalf("не удалось прочитать конфигурации сервисов: %v", err)
	}

	cluster := newCluster(serviceConfigs)
	for _, hostAddress := range config.Hosts {
		cluster.addHost(hostAddress)
	}

	go cluster.runReconcileLoop(time.Duration(config.CheckIntervalSeconds) * time.Second)
	go cluster.runAutoscaleLoop(time.Duration(config.AutoscaleIntervalSeconds) * time.Second)

	router := http.NewServeMux()
	router.HandleFunc("GET /status", cluster.handleStatus)
	router.HandleFunc("POST /services/{name}/scale", cluster.handleScale)
	router.HandleFunc("POST /hosts", cluster.handleAddHost)
	router.HandleFunc("POST /hosts/register", cluster.handleRegisterHost)
	router.HandleFunc("GET /artifacts/{name}", newArtifactsHandler(config.ArtifactsDirectory))
	router.HandleFunc("/api/{service}/{path...}", cluster.handleProxy)

	log.Printf("контроллер слушает %s", config.ListenAddress)
	log.Fatal(http.ListenAndServe(config.ListenAddress, router))
}
