package metrics

import (
	"fmt"
	"sync"
	"time"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/resilience"
	"k8s.io/client-go/rest"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

var (
	metricsClient *metricsclientset.Clientset
	clientLoader  func() (*metricsclientset.Clientset, error)
	mu            sync.RWMutex
	// One shared instance: the availability probe, rate limiter and circuit
	// breaker only mean something when every caller goes through the same one.
	instance     *MetricsClient
	instanceOnce sync.Once
)

func InitMetricsClient() (*MetricsClient, error) {
	mu.RLock()
	if metricsClient != nil {
		defer mu.RUnlock()
		return createMetricsClientInstance(), nil
	}
	if _, err := clientLoader(); err != nil {
		defer mu.RUnlock()
		return nil, err
	}
	mu.RUnlock()

	mu.Lock()
	defer mu.Unlock()

	if metricsClient != nil {
		return createMetricsClientInstance(), nil
	}
	client, err := clientLoader()
	if err != nil {
		return nil, err
	}
	metricsClient = client

	return createMetricsClientInstance(), nil
}

func createMetricsClient() (*metricsclientset.Clientset, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrMetricsInClusterConfig), err)
	}

	client, err := metricsclientset.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrFailedToCreateMetricsClient), err)
	}

	return client, nil
}

func createMetricsClientInstance() *MetricsClient {
	instanceOnce.Do(func() {
		instance = &MetricsClient{
			Client:        metricsClient,
			Available:     false,
			LastCheck:     time.Time{},
			CheckInterval: constants.AvailabilityCheckInterval,
			RateLimiter:   resilience.NewRateLimiter(constants.MetricsAPIRateLimit),
			CircuitBreaker: resilience.NewCircuitBreaker(
				constants.MetricsCircuitBreakerMaxFailures,
				constants.MetricsCircuitBreakerTimeout,
				constants.MetricsCircuitBreakerResetTimeout,
			),
		}
	})
	return instance
}

func makeMetricsClientLoader() func() (*metricsclientset.Clientset, error) {
	return sync.OnceValues(func() (*metricsclientset.Clientset, error) {
		client, err := createMetricsClient()
		if err != nil {
			metricsLogger.Warn(string(constants.InfoMetricsAPIUnavailable))
			return nil, err
		}
		return client, nil
	})
}

func init() {
	clientLoader = makeMetricsClientLoader()
}
