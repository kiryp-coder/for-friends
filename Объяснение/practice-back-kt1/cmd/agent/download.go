// Скачивание бинарника сервиса (артефакта) у контроллера.
// Зачем: на новом хосте стоит только агент. Сервис клуба туда никто руками не копирует —
// агент сам скачает его при первом запуске реплики. Это и есть «на новые ноды сервисы
// будут автоматически развёрнуты».
package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath" // склеивать пути правильно для ОС
	"time"
)

// downloadArtifact — вернуть путь к бинарнику; скачать, если его ещё нет.
func (agent *Agent) downloadArtifact(artifactName string) (string, error) {
	// Только одно скачивание за раз (см. downloadMutex в agent.go).
	agent.downloadMutex.Lock()
	defer agent.downloadMutex.Unlock()

	// Например /opt/cluster/agent-data/artifacts/club
	artifactsDirectory := filepath.Join(agent.workDirectory, "artifacts")
	// Abs — сделать путь абсолютным, чтобы exec.Command точно нашёл файл.
	binaryPath, err := filepath.Abs(filepath.Join(artifactsDirectory, artifactName))
	if err != nil {
		return "", err
	}

	// os.Stat без ошибки = файл уже есть → скачивать не нужно (второй и следующие запуски).
	_, err = os.Stat(binaryPath)
	if err == nil {
		return binaryPath, nil
	}

	// Создать папку (и все родительские). 0755 — права: владелец всё, остальные читать/запускать.
	err = os.MkdirAll(artifactsDirectory, 0755)
	if err != nil {
		return "", err
	}

	// Адрес вида http://172.26.135.182:8080/artifacts/club — обрабатывается
	// в контроллере функцией newArtifactsHandler (cmd/controller/api.go).
	downloadURL := agent.controllerURL + "/artifacts/" + artifactName
	log.Printf("скачиваю %s", downloadURL)

	// Таймаут 60 с — файл ~10 МБ, на медленной сети может качаться долго.
	client := http.Client{Timeout: 60 * time.Second}
	response, err := client.Get(downloadURL)
	if err != nil {
		return "", err
	}
	// Закрыть тело ответа в конце функции — иначе «утечёт» соединение.
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("контроллер не отдал файл %s: код %d", artifactName, response.StatusCode)
	}

	// Сначала пишем во временный файл, потом переименовываем.
	// Так никто не запустит недокачанный файл: он появится под нужным именем только целиком.
	temporaryPath := binaryPath + ".download"
	// Права 0755 — файл сразу исполняемый (иначе Linux не даст его запустить).
	file, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return "", err
	}
	// io.Copy — переливает данные из ответа сети в файл.
	_, err = io.Copy(file, response.Body)
	file.Close()
	if err != nil {
		return "", err
	}

	err = os.Rename(temporaryPath, binaryPath)
	if err != nil {
		return "", err
	}
	return binaryPath, nil
}
