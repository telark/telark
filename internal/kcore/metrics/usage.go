package metrics

import (
	"fmt"
	"time"

	"github.com/telark/telark/internal/api/logger"
	usage "github.com/telark/telark/internal/api/resources/application"
	globalshared "github.com/telark/telark/internal/api/shared"
	"github.com/telark/telark/internal/kcore/constants"
	corev1 "k8s.io/api/core/v1"
)

var usageLogger = logger.NewCustomLogger(constants.LoggerPrefixWorkloadUsage)

func BuildWorkloadUsage(namespace, selector string, pods []corev1.Pod) *usage.Usage {
	ug := &usage.Usage{
		Timestamp: time.Now().Format(time.RFC3339),
		Available: false,
		Resources: usage.ResourceUsage{
			TotalCPU:         globalshared.DefaultCPU,
			TotalMemory:      globalshared.DefaultMemory,
			UsagePerInstance: []usage.UsagePerInstance{},
		},
	}
	if len(pods) == constants.EmptySliceLength {
		return ug
	}
	ug.QoS = string(pods[constants.EmptySliceLength].Status.QOSClass)
	owned := podNames(pods)

	metricsAdapter, err := NewMetricsAdapter()
	if err != nil {
		usageLogger.Error(fmt.Sprintf(string(constants.ErrFailedToInitializeMetricsClient), err))
		return ug
	}

	if !IsMetricsAvailable(metricsAdapter) {
		return ug
	}

	podMetricsList, err := GetAllPodMetrics(metricsAdapter, namespace, selector, owned)
	if err != nil {
		return ug
	}

	if len(podMetricsList) == constants.EmptySliceLength {
		return ug
	}

	ug.Available = true
	ug.Resources = buildResourceFromPodMetricsList(podMetricsList)

	return ug
}

func podNames(pods []corev1.Pod) map[string]struct{} {
	names := make(map[string]struct{}, len(pods))
	for i := range pods {
		names[pods[i].Name] = struct{}{}
	}
	return names
}

func buildResourceFromPodMetricsList(
	podMetricsList []*PodMetrics,
) usage.ResourceUsage {
	instances := make(
		[]usage.UsagePerInstance,
		constants.EmptySliceLength,
		len(podMetricsList),
	)
	var totalCPU, totalMemory int64

	for _, podMetrics := range podMetricsList {
		instance := usage.UsagePerInstance{
			Name:       podMetrics.PodName,
			Containers: []usage.ContainerUsage{},
		}

		var instanceCPU, instanceMemory int64
		for containerName, containerMetrics := range podMetrics.Containers {
			containerUsage := usage.ContainerUsage{
				Name:   containerName,
				CPU:    containerMetrics.CPU,
				Memory: containerMetrics.Memory,
			}
			instance.Containers = append(instance.Containers, containerUsage)

			cpuValue := ParseCPU(containerMetrics.CPU)
			memoryValue := ParseMemory(containerMetrics.Memory)

			instanceCPU += cpuValue
			instanceMemory += memoryValue
		}

		instance.TotalCPU = FormatCPU(instanceCPU)
		instance.TotalMemory = FormatMemory(instanceMemory)

		instances = append(instances, instance)

		totalCPU += instanceCPU
		totalMemory += instanceMemory
	}

	return usage.ResourceUsage{
		TotalCPU:         FormatCPU(totalCPU),
		TotalMemory:      FormatMemory(totalMemory),
		UsagePerInstance: instances,
	}
}
