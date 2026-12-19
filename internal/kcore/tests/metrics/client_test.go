package metrics

import (
	"errors"
	"testing"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/metrics"
	"k8s.io/client-go/rest"
)

func TestInitMetricsClientOutsideACluster(t *testing.T) {
	t.Setenv(EnvServiceHost, TestEmptyString)
	want := InClusterConfigPrefix + rest.ErrNotInCluster.Error()
	for range InitMetricsClientCalls {
		mc, err := metrics.InitMetricsClient()
		if mc != nil || err == nil || err.Error() != want || !errors.Is(err, rest.ErrNotInCluster) {
			t.Errorf(ExpectedInClusterConfigError, err, want)
		}
	}
}

func TestNewMetricsAdapter(t *testing.T) {
	adapter, err := metrics.NewMetricsAdapter()
	if err != nil && adapter != nil {
		t.Errorf(ExpectedErrorForNilAdapter, adapter)
	}
}

func TestGetAllPodMetrics_NilAdapter(t *testing.T) {
	_, err := metrics.GetAllPodMetrics(nil, TestNamespace, TestSelector, nil)
	if err == nil || err.Error() != string(constants.ErrMetricsAdapterOrClientNil) {
		t.Errorf(ExpectedErrorForNilAdapterFormat, constants.ErrMetricsAdapterOrClientNil, err)
	}
}

// Only PodMetrics of the workload's own pods count: a pod the selector also lists but another controller owns is dropped.
func TestPodMetricsKeepOwnedPods(t *testing.T) {
	const stranger = "web-api-7d9f-x2"
	server := &podMetricsServer{pods: []string{TestPodName, stranger}}
	adapter := &metrics.MetricsAdapter{Client: metricsClientWith(t, server, false)}
	owned := map[string]struct{}{TestPodName: {}}

	all, err := metrics.GetAllPodMetrics(adapter, TestNamespace, TestSelector, owned)
	if err != nil || len(all) != onePod || all[first].PodName != TestPodName {
		t.Fatalf("GetAllPodMetrics = %+v, %v, want only %q", all, err, TestPodName)
	}
	if _, err := metrics.GetAllPodMetrics(adapter, TestNamespace, TestSelector, nil); err == nil ||
		err.Error() != string(constants.ErrNoPodsFoundMatchingSelectors) {
		t.Fatalf("GetAllPodMetrics with no owned pods = %v, want %q", err, constants.ErrNoPodsFoundMatchingSelectors)
	}
	if seen := server.seen(); len(seen) != metricsQueries || seen[first] != TestSelector {
		t.Fatalf("labelSelector queries = %q, want %q twice", seen, TestSelector)
	}
}
