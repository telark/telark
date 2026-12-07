package metrics

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/metrics/client"
	"github.com/telark/telark/internal/kcore/metrics/metricstypes"
	"github.com/telark/telark/internal/kcore/resilience/circuitbreaker"
	"github.com/telark/telark/internal/kcore/resilience/ratelimiting"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	metricsclientset "k8s.io/metrics/pkg/client/clientset/versioned"
)

const (
	breakerMaxFailures = 1
	labelSelectorParam = "labelSelector"
	podMetricsListKind = "PodMetricsList"
	metricsAPIVersion  = "metrics.k8s.io/v1beta1"
	contentTypeHeader  = "Content-Type"
	contentTypeJSON    = "application/json"
	onePod             = 1
	first              = 0
	metricsQueries     = 3
)

var errMetricsAPIDown = errors.New("metrics API down")

func metricsClient(t *testing.T, breakerOpen bool) *metricstypes.MetricsClient {
	t.Helper()
	return metricsClientWith(t, http.NotFoundHandler(), breakerOpen)
}

func metricsClientWith(t *testing.T, handler http.Handler, breakerOpen bool) *metricstypes.MetricsClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	clientset, err := metricsclientset.NewForConfig(&rest.Config{Host: server.URL})
	if err != nil {
		t.Fatalf("metrics clientset: %v", err)
	}
	breaker := circuitbreaker.NewCircuitBreaker(breakerMaxFailures, time.Minute, time.Hour)
	if breakerOpen {
		_ = breaker.Call(func() error { return errMetricsAPIDown })
	}
	return &metricstypes.MetricsClient{
		Client:         clientset,
		Available:      true,
		LastCheck:      time.Now(),
		CheckInterval:  time.Hour,
		RateLimiter:    ratelimiting.NewRateLimiter(TestRateLimitInterval),
		CircuitBreaker: breaker,
	}
}

func TestMetricsAPICallsReportOpenBreaker(t *testing.T) {
	calls := map[string]func(*metricstypes.MetricsClient) error{
		"get pod": func(mc *metricstypes.MetricsClient) error {
			_, err := client.GetPodMetrics(mc, TestNamespace, TestPodName)
			return err
		},
		"list pods": func(mc *metricstypes.MetricsClient) error {
			_, err := client.ListPodMetrics(mc, TestNamespace, TestSelector)
			return err
		},
	}
	for name, call := range calls {
		for _, open := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, breaker open %t", name, open), func(t *testing.T) {
				err := call(metricsClient(t, open))
				if err == nil || (err.Error() == string(constants.InfoMetricsAPICircuitBreakerOpen)) != open {
					t.Fatalf("breaker open=%t: got error %v", open, err)
				}
			})
		}
	}
}

// podMetricsServer answers every PodMetrics list with one entry per pod name and records each labelSelector query.
type podMetricsServer struct {
	mu        sync.Mutex
	selectors []string
	pods      []string
}

func (s *podMetricsServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.selectors = append(s.selectors, r.URL.Query().Get(labelSelectorParam))
	s.mu.Unlock()
	list := metricsv1beta1.PodMetricsList{TypeMeta: metav1.TypeMeta{Kind: podMetricsListKind, APIVersion: metricsAPIVersion}}
	for _, name := range s.pods {
		list.Items = append(list.Items, metricsv1beta1.PodMetrics{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: TestNamespace},
			Containers: []metricsv1beta1.ContainerMetrics{{
				Name: TestContainerName,
				Usage: corev1.ResourceList{
					corev1.ResourceCPU:    resource.MustParse(TestCPUString),
					corev1.ResourceMemory: resource.MustParse(TestMemoryStringMi),
				},
			}},
		})
	}
	w.Header().Set(contentTypeHeader, contentTypeJSON)
	_ = json.NewEncoder(w).Encode(list)
}

func (s *podMetricsServer) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.selectors)
}

// The workload's selector reaches metrics.k8s.io as the list's labelSelector, so the list covers the workload, not the namespace.
func TestListPodMetricsSendsLabelSelector(t *testing.T) {
	server := &podMetricsServer{pods: []string{TestPodName}}
	got, err := client.ListPodMetrics(metricsClientWith(t, server, false), TestNamespace, TestSelector)
	if err != nil || len(got) != onePod || got[first].PodName != TestPodName {
		t.Fatalf("ListPodMetrics = %+v, %v, want pod %q", got, err, TestPodName)
	}
	if seen := server.seen(); !slices.Equal(seen, []string{TestSelector}) {
		t.Fatalf("labelSelector queries = %q, want [%q]", seen, TestSelector)
	}
}
