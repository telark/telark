package metrics

import (
	"errors"
	"fmt"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

func ListPodMetrics(
	mc *MetricsClient,
	namespace, labelSelector string,
) ([]*PodMetrics, error) {
	if !IsClientAvailable(mc) {
		return nil, fmt.Errorf(constants.ErrorFormatString, constants.InfoMetricsAPIUnavailable)
	}

	mc.RateLimiter.Wait()

	var podMetricsList *metricsv1beta1.PodMetricsList
	err := mc.CircuitBreaker.Call(func() error {
		ctx, cancel := resilience.ContextWithTimeoutCause(constants.MetricsListTimeout)
		defer cancel()

		var apiErr error
		podMetricsList, apiErr = mc.Client.MetricsV1beta1().PodMetricses(namespace).List(
			ctx, metav1.ListOptions{LabelSelector: labelSelector})
		return apiErr
	})
	if err != nil {
		if errors.Is(err, resilience.ErrCircuitBreakerOpen) {
			return nil, fmt.Errorf(constants.ErrorFormatString, constants.InfoMetricsAPICircuitBreakerOpen)
		}
		return nil, fmt.Errorf(string(constants.InfoFailedToListPodMetrics), err)
	}

	metricsList := make([]*PodMetrics, constants.EmptySliceLength,
		len(podMetricsList.Items))
	for i := range podMetricsList.Items {
		metricsList = append(metricsList, ConvertToPodMetrics(&podMetricsList.Items[i]))
	}

	return metricsList, nil
}
