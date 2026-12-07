package metrics

import (
	"testing"

	"github.com/telark/telark/internal/kcore/metrics"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestBuildWorkloadUsage_EmptyNamespace(t *testing.T) {
	usage := metrics.BuildWorkloadUsage(TestEmptyString, TestEmptyString, nil)
	if usage != nil && usage.Available {
		t.Error(ExpectedUsageToBeUnavailableForEmptyNamespace)
	}
}

// QoS comes from the workload's first pod, even when the metrics API can't be reached.
func TestBuildWorkloadUsageTakesQoSFromFirstPod(t *testing.T) {
	pods := []corev1.Pod{
		{
			ObjectMeta: metav1.ObjectMeta{Name: TestPodName, Namespace: TestNamespace},
			Status:     corev1.PodStatus{QOSClass: corev1.PodQOSBurstable},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: TestPodName + "-2", Namespace: TestNamespace},
			Status:     corev1.PodStatus{QOSClass: corev1.PodQOSGuaranteed},
		},
	}
	usage := metrics.BuildWorkloadUsage(TestNamespace, TestSelector, pods)
	if usage == nil || usage.QoS != string(corev1.PodQOSBurstable) {
		t.Fatalf("BuildWorkloadUsage QoS = %+v, want %q", usage, corev1.PodQOSBurstable)
	}
}
