package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"practice-back-kt1/shared"
)

type ControllerConfig struct {
	ListenAddress            string   `json:"listenAddress"`
	ServicesDirectory        string   `json:"servicesDirectory"`
	ArtifactsDirectory       string   `json:"artifactsDirectory"`
	Hosts                    []string `json:"hosts"`
	CheckIntervalSeconds     int      `json:"checkIntervalSeconds"`
	AutoscaleIntervalSeconds int      `json:"autoscaleIntervalSeconds"`
}

type ServiceConfig struct {
	Name                   string              `json:"name"`
	BaseReplicas           int                 `json:"baseReplicas"`
	MaxReplicas            int                 `json:"maxReplicas"`
	ScaleUpWhenLoadAbove   float64             `json:"scaleUpWhenRequestsPerReplicaAbove"`
	ScaleDownWhenLoadBelow float64             `json:"scaleDownWhenRequestsPerReplicaBelow"`
	Launch                 shared.LaunchConfig `json:"launch"`
}

func loadControllerConfig(path string) (ControllerConfig, error) {
	var config ControllerConfig
	err := readJSONFile(path, &config)
	return config, err
}

func loadServiceConfigs(directory string) ([]ServiceConfig, error) {
	filePaths, err := filepath.Glob(filepath.Join(directory, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(filePaths) == 0 {
		return nil, fmt.Errorf("в папке %s нет конфигураций сервисов", directory)
	}

	serviceConfigs := []ServiceConfig{}
	for _, filePath := range filePaths {
		var serviceConfig ServiceConfig
		err := readJSONFile(filePath, &serviceConfig)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filePath, err)
		}
		serviceConfigs = append(serviceConfigs, serviceConfig)
	}
	return serviceConfigs, nil
}

func readJSONFile(path string, target any) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, target)
}
