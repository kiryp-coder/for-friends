// АВТОМАСШТАБИРОВАНИЕ — требования «увеличение реплик при росте нагрузки»
// и «уменьшение реплик, если нагрузка снизилась».
// Этот файл НЕ запускает и не останавливает реплики сам. Он только меняет ЖЕЛАЕМОЕ число
// (ExtraReplicas), а реальный запуск/остановку сделает цикл согласования (reconcile.go)
// на ближайшем обороте. Так у нас одно место, которое трогает реплики, — меньше путаницы.
package main

import "time"

// runAutoscaleLoop — каждые interval (5 с из controller.json) пересчитываем нагрузку.
func (cluster *Cluster) runAutoscaleLoop(interval time.Duration) {
	for {
		time.Sleep(interval)
		cluster.autoscaleOnce(interval)
	}
}

// autoscaleOnce — один пересчёт для всех сервисов.
func (cluster *Cluster) autoscaleOnce(interval time.Duration) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	for _, service := range cluster.services {
		// Нагрузка = сколько запросов прокси переслал за интервал / длительность интервала.
		// RequestCounter увеличивается в proxy.go на каждый клиентский запрос.
		service.RequestsPerSecond = float64(service.RequestCounter) / interval.Seconds()
		service.RequestCounter = 0 // начинаем считать заново

		desiredCount := service.BaseReplicas + service.ExtraReplicas
		// Если реплик 0 — делить на 0 нельзя, пропускаем.
		if desiredCount == 0 {
			continue
		}
		// Нагрузка НА ОДНУ реплику. Пример: 150 запросов/с на 6 реплик = 25 → больше 15 → добавить.
		// Делим на НУЖНОЕ число (а не на уже здоровое), чтобы не добавлять лишнего,
		// пока только что добавленная реплика ещё запускается.
		loadPerReplica := service.RequestsPerSecond / float64(desiredCount)

		// Нагрузка выше порога и есть запас до максимума → +1 реплика.
		if loadPerReplica > service.Config.ScaleUpWhenLoadAbove && desiredCount < service.Config.MaxReplicas {
			service.ExtraReplicas++
			cluster.addEvent("%s: нагрузка %.1f запросов/с на реплику — добавляю реплику (станет %d)",
				service.Config.Name, loadPerReplica, desiredCount+1)
			continue
		}

		// Нагрузка ниже порога и есть добавленные под нагрузку реплики → −1.
		// Базовые реплики (BaseReplicas) автомасштабирование НЕ трогает — их задал человек.
		if loadPerReplica < service.Config.ScaleDownWhenLoadBelow && service.ExtraReplicas > 0 {
			service.ExtraReplicas--
			cluster.addEvent("%s: нагрузка %.1f запросов/с на реплику — убираю лишнюю реплику (станет %d)",
				service.Config.Name, loadPerReplica, desiredCount-1)
		}
		// Между порогами (5..15) — ничего не делаем. Этот «коридор» не даёт числу реплик
		// прыгать туда-сюда каждые 5 секунд.
	}
}
