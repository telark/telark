package metrics

import (
	"errors"
	"testing"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/metrics/client"
	"github.com/telark/telark/internal/kcore/metrics/metricstypes"
	"k8s.io/client-go/rest"
)

func TestInitMetricsClient(t *testing.T) {
	client.ResetClient()
	_, err := client.InitMetricsClient()
	if err != nil {
		t.Logf(ExpectedInitMetricsClientReturnedError, err)
	}
}

func TestInitMetricsClientOutsideACluster(t *testing.T) {
	t.Setenv(EnvServiceHost, TestEmptyString)
	client.ResetClient()
	t.Cleanup(client.ResetClient)
	_, err := client.InitMetricsClient()
	want := InClusterConfigPrefix + rest.ErrNotInCluster.Error()
	if err == nil || err.Error() != want || !errors.Is(err, rest.ErrNotInCluster) {
		t.Errorf(ExpectedInClusterConfigError, err, want)
	}
}

func TestResetClient(t *testing.T) {
	client.ResetClient()
	mc, err := client.InitMetricsClient()
	if mc == nil && err == nil {
		t.Error(ExpectedClientOrErrorAfterReset)
	}
}

func TestNewMetricsAdapter(t *testing.T) {
	adapter, err := client.NewMetricsAdapter()
	if err != nil && adapter != nil {
		t.Errorf(ExpectedErrorForNilAdapter, adapter)
	}
}

func TestGetWorkloadMetrics_NilAdapter(t *testing.T) {
	_, err := client.GetWorkloadMetrics(nil, TestNamespace, TestSelector, nil)
	if err == nil || err.Error() != string(constants.ErrMetricsAdapterOrClientNil) {
		t.Errorf(ExpectedErrorForNilAdapterFormat, constants.ErrMetricsAdapterOrClientNil, err)
	}
}

func TestGetAllPodMetrics_NilAdapter(t *testing.T) {
	_, err := client.GetAllPodMetrics(nil, TestNamespace, TestSelector, nil)
	if err == nil || err.Error() != string(constants.ErrMetricsAdapterOrClientNil) {
		t.Errorf(ExpectedErrorForNilAdapterFormat, constants.ErrMetricsAdapterOrClientNil, err)
	}
}

func TestAdapterGetContainerMetrics_NilAdapter(t *testing.T) {
	_, err := client.AdapterGetContainerMetrics(nil, TestNamespace, TestPodName, TestContainerName)
	if err == nil || err.Error() != string(constants.ErrMetricsAdapterOrClientNil) {
		t.Errorf(ExpectedErrorForNilAdapterFormat, constants.ErrMetricsAdapterOrClientNil, err)
	}
}

// Only PodMetrics of the workload's own pods count: a pod the selector also lists but another controller owns is dropped.
func TestPodMetricsKeepOwnedPods(t *testing.T) {
	const stranger = "web-api-7d9f-x2"
	server := &podMetricsServer{pods: []string{TestPodName, stranger}}
	adapter := &metricstypes.MetricsAdapter{Client: metricsClientWith(t, server, false)}
	owned := map[string]struct{}{TestPodName: {}}

	all, err := client.GetAllPodMetrics(adapter, TestNamespace, TestSelector, owned)
	if err != nil || len(all) != onePod || all[first].PodName != TestPodName {
		t.Fatalf("GetAllPodMetrics = %+v, %v, want only %q", all, err, TestPodName)
	}
	byContainer, err := client.GetWorkloadMetrics(adapter, TestNamespace, TestSelector, owned)
	if err != nil || len(byContainer) != onePod || byContainer[TestContainerName] == nil {
		t.Fatalf("GetWorkloadMetrics = %+v, %v, want container %q", byContainer, err, TestContainerName)
	}
	if _, err := client.GetAllPodMetrics(adapter, TestNamespace, TestSelector, nil); err == nil ||
		err.Error() != string(constants.ErrNoPodsFoundMatchingSelectors) {
		t.Fatalf("GetAllPodMetrics with no owned pods = %v, want %q", err, constants.ErrNoPodsFoundMatchingSelectors)
	}
	if seen := server.seen(); len(seen) != metricsQueries || seen[first] != TestSelector {
		t.Fatalf("labelSelector queries = %q, want %q three times", seen, TestSelector)
	}
}
