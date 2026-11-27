package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func (agent *Agent) downloadArtifact(artifactName string) (string, error) {
	agent.downloadMutex.Lock()
	defer agent.downloadMutex.Unlock()

	artifactsDirectory := filepath.Join(agent.workDirectory, "artifacts")
	binaryPath, err := filepath.Abs(filepath.Join(artifactsDirectory, artifactName))
	if err != nil {
		return "", err
	}

	_, err = os.Stat(binaryPath)
	if err == nil {
		return binaryPath, nil
	}

	err = os.MkdirAll(artifactsDirectory, 0755)
	if err != nil {
		return "", err
	}

	downloadURL := agent.controllerURL + "/artifacts/" + artifactName
	log.Printf("скачиваю %s", downloadURL)

	client := http.Client{Timeout: 60 * time.Second}
	response, err := client.Get(downloadURL)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("контроллер не отдал файл %s: код %d", artifactName, response.StatusCode)
	}

	temporaryPath := binaryPath + ".download"
	file, err := os.OpenFile(temporaryPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0755)
	if err != nil {
		return "", err
	}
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
