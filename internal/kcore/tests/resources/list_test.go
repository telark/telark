package resources

import (
	"errors"
	"testing"

	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/kcore/resources/core"
	"github.com/telark/telark/internal/kcore/resources/workload"
	k8scorev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/rest"
)

func listed[T any](list func(string) ([]T, error)) func() (bool, error) {
	return func() (bool, error) {
		items, err := list(TestWorkloadNamespace)
		return items == nil, err
	}
}

// Off-cluster the shared clientset can't load (rest.InClusterConfig reads a fixed
// token path), so every list wrapper returns that error and no items.
func TestListWrappersOutsideACluster(t *testing.T) {
	t.Setenv(EnvServiceHost, TestEmptyString)
	cases := map[string]func() (bool, error){
		"deployments":     listed(workload.GetDeploymentsByNamespace),
		"statefulsets":    listed(workload.GetStatefulSetsByNamespace),
		"daemonsets":      listed(workload.GetDaemonSetsByNamespace),
		"jobs":            listed(workload.GetJobsByNamespace),
		"cronjobs":        listed(workload.GetCronJobsByNamespace),
		"configmaps":      listed(core.GetConfigMapsByNamespace),
		"secrets":         listed(core.GetSecretsByNamespace),
		"serviceaccounts": listed(core.GetServiceAccountsByNamespace),
		"pvcs":            listed(core.GetPersistentVolumeClaimsByNamespace),
		"services":        listed(core.GetServicesByNamespace),
		"ingresses":       listed(core.GetIngressesByNamespace),
		"networkpolicies": listed(core.GetNetworkPoliciesByNamespace),
		"hpas":            listed(core.GetHorizontalPodAutoscalersByNamespace),
		"namespaces": listed(func(string) ([]k8scorev1.Namespace, error) {
			return core.GetAllNamespaces()
		}),
	}
	for name, call := range cases {
		if empty, err := call(); !empty || !errors.Is(err, rest.ErrNotInCluster) {
			t.Errorf(ExpectedListOutsideACluster, name, empty, err)
		}
	}
}

// An empty namespace would list every namespace's Services, so it is refused before any call.
func TestServicesRefuseAnEmptyNamespace(t *testing.T) {
	services, err := core.GetServicesByNamespace(TestEmptyString)
	if services != nil || err == nil || err.Error() != string(dataerrors.ErrK8sEmptyNsOrResName) {
		t.Fatalf("services = %v, %v, want the empty-namespace refusal", services, err)
	}
}
