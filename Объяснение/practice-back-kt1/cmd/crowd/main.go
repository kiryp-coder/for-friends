// ГЕНЕРАТОР НАГРУЗКИ «толпа в клубе». Не часть кластера — это инструмент для демонстрации:
// шлёт много запросов в секунду через контроллер, чтобы показать автомасштабирование
// и то, что балансировщик раскидывает запросы по разным репликам.
// Запускается на Windows: bin\crowd.exe (через demo\crowd.ps1).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"sort"
	"sync"
	"time"
)

// ClubAnswer — из ответа клуба нам нужны только два поля: кто ответил.
// Остальные поля JSON (data) просто игнорируются при разборе.
type ClubAnswer struct {
	ReplicaID string `json:"replicaId"`
	Host      string `json:"host"`
}

// Statistics — счётчики за одну секунду. Запросы идут параллельно (в горутинах),
// поэтому счётчики защищены мьютексом.
type Statistics struct {
	mutex            sync.Mutex
	answersByReplica map[string]int // "club-a1@vm2" → сколько раз ответила
	errors           int
}

func main() {
	// Параметры командной строки, например: crowd.exe -rps 150 -seconds 25 -url http://...
	targetURL := flag.String("url", "http://127.0.0.1:8080/api/club/price?zone=vip&hours=3", "куда слать запросы")
	requestsPerSecond := flag.Int("rps", 50, "сколько запросов в секунду")
	durationSeconds := flag.Int("seconds", 60, "сколько секунд слать запросы")
	flag.Parse()

	fmt.Printf("Толпа идёт в клуб: %d запросов/с в течение %d с на %s\n", *requestsPerSecond, *durationSeconds, *targetURL)

	client := &http.Client{Timeout: 5 * time.Second}
	// Пауза между запросами: 1 секунда / 150 ≈ 6,7 мс. Так запросы идут ровно, а не пачкой.
	pauseBetweenRequests := time.Second / time.Duration(*requestsPerSecond)

	for second := 1; second <= *durationSeconds; second++ {
		statistics := &Statistics{answersByReplica: map[string]int{}}
		// WaitGroup — «счётчик незаконченных дел»: ждём, пока все запросы этой секунды получат ответ.
		var waitGroup sync.WaitGroup

		for request := 0; request < *requestsPerSecond; request++ {
			waitGroup.Add(1)
			// Каждый запрос — в своей горутине, чтобы не ждать ответа перед отправкой следующего.
			go func() {
				defer waitGroup.Done()
				sendOneRequest(client, *targetURL, statistics)
			}()
			time.Sleep(pauseBetweenRequests)
		}

		waitGroup.Wait()
		printSecondResult(second, statistics)
	}
}

// sendOneRequest — один запрос и учёт результата.
func sendOneRequest(client *http.Client, targetURL string, statistics *Statistics) {
	response, err := client.Get(targetURL)
	if err != nil {
		statistics.addError()
		return
	}
	defer response.Body.Close()

	var answer ClubAnswer
	err = json.NewDecoder(response.Body).Decode(&answer)
	if err != nil || response.StatusCode != http.StatusOK {
		statistics.addError()
		return
	}
	statistics.addAnswer(answer.ReplicaID + "@" + answer.Host)
}

func (statistics *Statistics) addAnswer(replica string) {
	statistics.mutex.Lock()
	statistics.answersByReplica[replica]++
	statistics.mutex.Unlock()
}

func (statistics *Statistics) addError() {
	statistics.mutex.Lock()
	statistics.errors++
	statistics.mutex.Unlock()
}

// printSecondResult — строка вида «сек 3 | ошибок: 0 | ответили: club-a1@vm1=25 club-b2@vm2=25 ...».
// По ней видно: нагрузка делится поровну, а по мере работы autoscaler'а реплик в строке становится больше.
func printSecondResult(second int, statistics *Statistics) {
	replicas := []string{}
	for replica := range statistics.answersByReplica {
		replicas = append(replicas, replica)
	}
	sort.Strings(replicas)

	line := fmt.Sprintf("сек %3d | ошибок: %d | ответили:", second, statistics.errors)
	for _, replica := range replicas {
		line += fmt.Sprintf(" %s=%d", replica, statistics.answersByReplica[replica])
	}
	fmt.Println(line)
}
