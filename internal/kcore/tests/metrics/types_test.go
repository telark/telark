package metrics

import (
	"testing"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/metrics"
)

func TestContainerMetricsStruct(t *testing.T) {
	cm := metrics.ContainerMetrics{CPU: TestCPUString, Memory: TestMemoryStringMi, Pod: TestPodName}
	if cm.CPU != TestCPUString || cm.Memory != TestMemoryStringMi || cm.Pod != TestPodName {
		t.Error(ExpectedContainerMetricsStructFieldsNotSet)
	}
}

func TestPodMetricsStruct(t *testing.T) {
	pm := metrics.PodMetrics{
		PodName:     TestPodName,
		Namespace:   TestNamespace,
		Containers:  map[string]metrics.ContainerMetrics{},
		TotalCPU:    TestCPUString,
		TotalMemory: TestMemoryStringMi,
	}
	if pm.PodName != TestPodName || pm.Namespace != TestNamespace ||
		len(pm.Containers) != constants.EmptySliceLength || pm.TotalCPU != TestCPUString ||
		pm.TotalMemory != TestMemoryStringMi {
		t.Error(ExpectedPodMetricsStructFieldsNotSet)
	}
}

func TestMetricsClientStruct(_ *testing.T) {
	_ = &metrics.MetricsClient{}
}

func TestMetricsAdapterStruct(_ *testing.T) {
	_ = &metrics.MetricsAdapter{}
}
