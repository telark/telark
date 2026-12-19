package metrics

import (
	"testing"

	"github.com/telark/telark/internal/kcore/metrics"
	"github.com/telark/telark/internal/kcore/resilience"
)

func TestIsClientAvailable_Nil(t *testing.T) {
	var mc *metrics.MetricsClient
	if metrics.IsClientAvailable(mc) {
		t.Error(ExpectedFalseForNilMetricsClient)
	}
}

func TestIsClientAvailable_Default(t *testing.T) {
	mc := &metrics.MetricsClient{
		RateLimiter: resilience.NewRateLimiter(TestRateLimitInterval),
	}
	if metrics.IsClientAvailable(mc) {
		t.Error(ExpectedFalseForUnreachableMetricsAPI)
	}
}
