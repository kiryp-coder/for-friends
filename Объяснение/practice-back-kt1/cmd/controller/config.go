// Чтение настроек контроллера и КОНФИГУРАЦИЙ СЕРВИСОВ из JSON-файлов.
// Конфигурации лежат только на машине контроллера — агенты их не видят (условие задания).
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"practice-back-kt1/shared"
)

// ControllerConfig — настройки самого контроллера, файл controller.json.
// На ВМ этот файл генерирует deploy/common.ps1 → Write-ControllerConfig (вписывает IP хостов).
type ControllerConfig struct {
	// На каком адресе слушать, ":8080" — порт 8080 на всех интерфейсах.
	ListenAddress string `json:"listenAddress"`
	// Папка с конфигурациями сервисов (services/club.json).
	ServicesDirectory string `json:"servicesDirectory"`
	// Папка с бинарниками сервисов, которые агенты скачивают (artifacts/club).
	ArtifactsDirectory string `json:"artifactsDirectory"`
	// «ОБЪЯВЛЕННЫЕ ХОСТЫ» из задания: адреса агентов, которые контроллер опрашивает с самого старта.
	// Новые хосты добавляются ещё и саморегистрацией агентов.
	Hosts []string `json:"hosts"`
	// Как часто опрашивать агентов и проверять здоровье (2 с).
	CheckIntervalSeconds int `json:"checkIntervalSeconds"`
	// Как часто пересчитывать нагрузку для автомасштабирования (5 с).
	AutoscaleIntervalSeconds int `json:"autoscaleIntervalSeconds"`
}

// ServiceConfig — конфигурация одного сервиса (файл services/club.json).
type ServiceConfig struct {
	Name string `json:"name"` // "club" — по этому имени работает прокси /api/club/...
	// Сколько реплик поднимать по умолчанию при старте кластера (у нас 3).
	BaseReplicas int `json:"baseReplicas"`
	// Потолок: больше этого автомасштабирование и ручной запрос не поднимут (8).
	MaxReplicas int `json:"maxReplicas"`
	// Пороги автомасштабирования в «запросах в секунду на одну реплику».
	ScaleUpWhenLoadAbove   float64 `json:"scaleUpWhenRequestsPerReplicaAbove"`   // > 15 — добавить
	ScaleDownWhenLoadBelow float64 `json:"scaleDownWhenRequestsPerReplicaBelow"` // < 5 — убрать лишнюю
	// Как запускать: эта часть целиком уходит агенту в запросе на запуск.
	Launch shared.LaunchConfig `json:"launch"`
}

// loadControllerConfig — прочитать controller.json.
func loadControllerConfig(path string) (ControllerConfig, error) {
	var config ControllerConfig
	err := readJSONFile(path, &config)
	return config, err
}

// loadServiceConfigs — прочитать ВСЕ *.json из папки services.
// Хочешь второй сервис в кластере — просто положи рядом второй файл, код менять не нужно.
// Если бы конфиги лежали в S3 (вариант из задания) — поменялась бы только эта функция.
func loadServiceConfigs(directory string) ([]ServiceConfig, error) {
	// Glob — найти файлы по шаблону, как в проводнике «*.json».
	filePaths, err := filepath.Glob(filepath.Join(directory, "*.json"))
	if err != nil {
		return nil, err
	}
	// Без сервисов контроллеру нечего делать — сразу ошибка (main завершит программу).
	if len(filePaths) == 0 {
		return nil, fmt.Errorf("в папке %s нет конфигураций сервисов", directory)
	}

	serviceConfigs := []ServiceConfig{}
	for _, filePath := range filePaths {
		var serviceConfig ServiceConfig
		err := readJSONFile(filePath, &serviceConfig)
		if err != nil {
			// %w — «завернуть» исходную ошибку, добавив имя файла, чтобы было понятно, где опечатка.
			return nil, fmt.Errorf("%s: %w", filePath, err)
		}
		serviceConfigs = append(serviceConfigs, serviceConfig)
	}
	return serviceConfigs, nil
}

// readJSONFile — прочитать файл целиком и разобрать JSON в переданную структуру.
// target any — «куда угодно»: сюда передаём &config или &serviceConfig.
func readJSONFile(path string, target any) error {
	content, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(content, target)
}
