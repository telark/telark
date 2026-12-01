package metrics

import (
	"errors"
	"testing"

	"github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/metrics/client"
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
	_, err := client.GetWorkloadMetrics(nil, TestNamespace, TestSelectors)
	if err == nil || err.Error() != string(constants.ErrMetricsAdapterOrClientNil) {
		t.Errorf(ExpectedErrorForNilAdapterFormat, constants.ErrMetricsAdapterOrClientNil, err)
	}
}

func TestGetAllPodMetrics_NilAdapter(t *testing.T) {
	_, err := client.GetAllPodMetrics(nil, TestNamespace, TestSelectors)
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
