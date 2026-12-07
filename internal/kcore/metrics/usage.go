package metrics

import (
	"fmt"
	"time"

	"github.com/telark/telark/internal/data/logger"
	usage "github.com/telark/telark/internal/data/resources/application"
	globalshared "github.com/telark/telark/internal/data/shared"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/metrics/client"
	"github.com/telark/telark/internal/kcore/metrics/metricstypes"
	"github.com/telark/telark/internal/kcore/metrics/metricsutils"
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

	metricsAdapter, err := client.NewMetricsAdapter()
	if err != nil {
		usageLogger.Error(fmt.Sprintf(string(constants.ErrFailedToInitializeMetricsClient), err))
		return ug
	}

	if !client.IsMetricsAvailable(metricsAdapter) {
		return ug
	}

	podMetricsList, err := client.GetAllPodMetrics(metricsAdapter, namespace, selector, owned)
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
	podMetricsList []*metricstypes.PodMetrics,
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

			cpuValue := metricsutils.ParseCPU(containerMetrics.CPU)
			memoryValue := metricsutils.ParseMemory(containerMetrics.Memory)

			instanceCPU += cpuValue
			instanceMemory += memoryValue
		}

		instance.TotalCPU = metricsutils.FormatCPU(instanceCPU)
		instance.TotalMemory = metricsutils.FormatMemory(instanceMemory)

		instances = append(instances, instance)

		totalCPU += instanceCPU
		totalMemory += instanceMemory
	}

	return usage.ResourceUsage{
		TotalCPU:         metricsutils.FormatCPU(totalCPU),
		TotalMemory:      metricsutils.FormatMemory(totalMemory),
		UsagePerInstance: instances,
	}
}
