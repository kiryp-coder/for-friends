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

type ClubAnswer struct {
	ReplicaID string `json:"replicaId"`
	Host      string `json:"host"`
}

type Statistics struct {
	mutex            sync.Mutex
	answersByReplica map[string]int
	errors           int
}

func main() {
	targetURL := flag.String("url", "http://127.0.0.1:8080/api/club/price?zone=vip&hours=3", "куда слать запросы")
	requestsPerSecond := flag.Int("rps", 50, "сколько запросов в секунду")
	durationSeconds := flag.Int("seconds", 60, "сколько секунд слать запросы")
	flag.Parse()

	fmt.Printf("Толпа идёт в клуб: %d запросов/с в течение %d с на %s\n", *requestsPerSecond, *durationSeconds, *targetURL)

	client := &http.Client{Timeout: 5 * time.Second}
	pauseBetweenRequests := time.Second / time.Duration(*requestsPerSecond)

	for second := 1; second <= *durationSeconds; second++ {
		statistics := &Statistics{answersByReplica: map[string]int{}}
		var waitGroup sync.WaitGroup

		for request := 0; request < *requestsPerSecond; request++ {
			waitGroup.Add(1)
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
