package metrics

import (
	"sync"
	"time"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

var metricsLogger = logger.NewCustomLogger(constants.LoggerPrefixK8sMetrics)

type (
	ContainerMetrics struct {
		CPU    string `json:"cpu"`
		Memory string `json:"memory"`
		Pod    string `json:"pod"`
	}

	PodMetrics struct {
		PodName     string                      `json:"podName"`
		Namespace   string                      `json:"namespace"`
		Containers  map[string]ContainerMetrics `json:"containers"`
		TotalCPU    string                      `json:"totalCPU"`
		TotalMemory string                      `json:"totalMemory"`
	}

	MetricsClient struct {
		Client         *metricsclientset.Clientset
		Available      bool
		LastCheck      time.Time
		CheckInterval  time.Duration
		RateLimiter    *resilience.RateLimiter
		CircuitBreaker *resilience.CircuitBreaker
		Mu             sync.RWMutex
	}

	MetricsAdapter struct {
		Client *MetricsClient
	}
)
