package metrics

import (
	"github.com/telark/telark/internal/data/resources/application"
	kcoreconstants "github.com/telark/telark/internal/kcore/constants"
	"github.com/telark/telark/internal/kcore/k8sclient"
	kcoremetrics "github.com/telark/telark/internal/kcore/metrics"
	"github.com/telark/telark/internal/kcore/resilience/timeout"
	"github.com/telark/telark/internal/kcore/resources/workload"
	"github.com/telark/telark/services/discovery/internal/constants"
	corev1 "k8s.io/api/core/v1"
)

func PopulateApplicationMetrics(app *application.Application) {
	if app == nil {
		return
	}
	app.Metrics.Derived = computeDerivedMetrics(app)
	app.Metrics.Workloads = collectWorkloadUsageEntries(app)
}

func collectWorkloadUsageEntries(app *application.Application) []application.WorkloadUsage {
	prevWorkloads := app.Metrics.Workloads
	seen := make(map[workloadAnchorKey]struct{})
	out := make([]application.WorkloadUsage, constants.DefaultInitValue)
	for i := range app.Resources {
		r := app.Resources[i]
		if !isWorkloadAnchorKind(r.Kind) {
			continue
		}
		k := workloadAnchorKey{r.Namespace, r.Kind, r.Name}
		if _, dup := seen[k]; dup {
			continue
		}
		seen[k] = struct{}{}
		existing := findExistingBaseline(prevWorkloads, r.Namespace, r.Kind, r.Name)
		out = append(out, workloadUsageForResource(r, existing))
	}
	return out
}

// A non-zero Replicas field means the baseline was seeded from a V1 snapshot and must not be
// overwritten by a live ReadMetricsBaseline call.
func findExistingBaseline(
	workloads []application.WorkloadUsage,
	ns, kind, name string,
) *application.MetricsBaseline {
	for i := range workloads {
		w := &workloads[i]
		if w.Namespace == ns && w.ResourceKind == kind && w.ResourceName == name {
			return &w.Baseline
		}
	}
	return nil
}

func workloadUsageForResource(r application.Resource, existing *application.MetricsBaseline) application.WorkloadUsage {
	var baseline application.MetricsBaseline
	if existing != nil && existing.Replicas != constants.DefaultInitValue {
		baseline = *existing
	} else {
		baseline = workload.ReadMetricsBaseline(r.Namespace, r.Kind, r.Name)
	}
	wu := application.WorkloadUsage{
		ResourceName: r.Name,
		ResourceKind: r.Kind,
		Namespace:    r.Namespace,
		Baseline:     baseline,
	}
	// No replicas, no pods: skip the pod list and the metrics API round trips.
	if baseline.Replicas == int32(constants.DefaultInitValue) {
		return wu
	}
	pods, selector := workloadPods(r)
	if u := kcoremetrics.BuildWorkloadUsage(r.Namespace, selector, pods); u != nil {
		wu.Usage = *u
	}
	return wu
}

func workloadPods(r application.Resource) ([]corev1.Pod, string) {
	client, err := k8sclient.InitKubernetesClient()
	if err != nil {
		return nil, constants.EmptyString
	}
	ctx, cancel := timeout.ContextWithTimeoutCause(kcoreconstants.PodListTimeout)
	defer cancel()
	pods, selector, err := workload.ListWorkloadPods(ctx, client, r.Namespace, r.Kind, r.Name)
	if err != nil {
		return nil, constants.EmptyString
	}
	return pods, selector
}
