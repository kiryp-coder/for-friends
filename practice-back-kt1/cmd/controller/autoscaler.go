package main

import "time"

func (cluster *Cluster) runAutoscaleLoop(interval time.Duration) {
	for {
		time.Sleep(interval)
		cluster.autoscaleOnce(interval)
	}
}

func (cluster *Cluster) autoscaleOnce(interval time.Duration) {
	cluster.mutex.Lock()
	defer cluster.mutex.Unlock()

	for _, service := range cluster.services {
		service.RequestsPerSecond = float64(service.RequestCounter) / interval.Seconds()
		service.RequestCounter = 0

		desiredCount := service.BaseReplicas + service.ExtraReplicas
		if desiredCount == 0 {
			continue
		}
		loadPerReplica := service.RequestsPerSecond / float64(desiredCount)

		if loadPerReplica > service.Config.ScaleUpWhenLoadAbove && desiredCount < service.Config.MaxReplicas {
			service.ExtraReplicas++
			cluster.addEvent("%s: нагрузка %.1f запросов/с на реплику — добавляю реплику (станет %d)",
				service.Config.Name, loadPerReplica, desiredCount+1)
			continue
		}

		if loadPerReplica < service.Config.ScaleDownWhenLoadBelow && service.ExtraReplicas > 0 {
			service.ExtraReplicas--
			cluster.addEvent("%s: нагрузка %.1f запросов/с на реплику — убираю лишнюю реплику (станет %d)",
				service.Config.Name, loadPerReplica, desiredCount-1)
		}
	}
}
