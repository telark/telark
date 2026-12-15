package images

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	appresource "github.com/telark/telark/internal/data/resources/application"
	restshared "github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/services/discovery/internal/constants"
	corev1 "k8s.io/api/core/v1"
)

// owners maps each workload to the application that lists it. nil, when the applications can't be read, tells the
// pass to keep each row's last ones.
func (c *Collector) owners() map[workloadKey]imagedata.AppRef {
	if c.settings.Applications == nil {
		return nil
	}
	apps, err := c.settings.Applications()
	if err != nil {
		c.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnRegistryApplications), err))
		return nil
	}
	owners := map[workloadKey]imagedata.AppRef{}
	for _, app := range apps {
		for _, resource := range app.Resources {
			wk := workloadKey{namespace: resource.Namespace, kind: strings.ToLower(resource.Kind), name: resource.Name}
			owners[wk] = imagedata.AppRef{Name: app.Name, DisplayName: app.DisplayName}
		}
	}
	return owners
}

func (st *passState) applications(r *repoAgg, old *imagedata.RepositorySummary) (refs []imagedata.AppRef, total int) {
	if st.owners == nil {
		return old.Applications, old.ApplicationsTotal
	}
	return st.owned(maps.Keys(r.workloads))
}

// versionApplications names the applications of the workloads that run one version: none when the applications
// can't be read, which mergeVersions fills from the stored version.
func (st *passState) versionApplications(v *versionAgg) (refs []imagedata.AppRef, total int) {
	workloads := make([]workloadKey, constants.DefaultInitValue, len(v.refs))
	for ref := range v.refs {
		workloads = append(workloads, workloadKey{namespace: ref.Namespace, kind: ref.Kind, name: ref.Name})
	}
	return st.owned(slices.Values(workloads))
}

func (st *passState) owned(workloads iter.Seq[workloadKey]) (refs []imagedata.AppRef, total int) {
	found := map[string]imagedata.AppRef{}
	for wk := range workloads {
		if app, owned := st.owners[wk]; owned {
			found[app.Name] = app
		}
	}
	names := slices.Sorted(maps.Keys(found))
	for _, name := range names[:min(len(names), imagedata.MaxApplicationsPerRepo)] {
		refs = append(refs, found[name])
	}
	return refs, len(names)
}

// pull records the names of the pull secrets a workload's pods carry: names only, the Secrets are never read.
func (a *aggregate) pull(wk workloadKey, pod *corev1.Pod) {
	if len(pod.Spec.ImagePullSecrets) == constants.DefaultInitValue {
		return
	}
	if a.pulls[wk] == nil {
		a.pulls[wk] = map[string]int{}
	}
	for _, secret := range pod.Spec.ImagePullSecrets {
		a.pulls[wk][secret.Name]++
	}
}

func (a *aggregate) pullSecrets(wk workloadKey) []string {
	names := topBy(a.pulls[wk], identity, imagedata.MaxPullSecretsPerWorkload)
	slices.Sort(names)
	return names
}

// Application lists the containers of an application's workloads from the inventory. It answers nil for an
// application the exporter does not hold.
func (c *Collector) Application(ctx context.Context, name string) (*ApplicationData, error) {
	excluded, mark, err := c.excluded(ctx)
	if err != nil {
		return nil, err
	}
	app, err := c.settings.Application(name)
	if errors.Is(err, restshared.ErrNotFound) || (err == nil && app == nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesRead), err)
	}
	meta, err := readMeta(ctx, c.settings.Redis)
	if err != nil {
		return nil, err
	}
	data := &ApplicationData{Application: app.Name, Containers: []WorkloadContainer{}}
	if meta.Excluded != mark {
		return data, c.applicationScans(ctx, data)
	}
	data.CollectedAt = meta.LastPassAt
	workloads, keys := tracked(app.Resources, excluded)
	err = readHashes(ctx, c.settings.Redis, keys, func(i int, stored map[string]string) {
		for _, field := range slices.Sorted(maps.Keys(stored)) {
			if record, ok := decode[imagedata.ContainerImage](stored[field]); ok {
				record.Digests = nonNil(record.Digests)
				data.Containers = append(data.Containers, WorkloadContainer{
					Namespace: workloads[i].namespace, Kind: workloads[i].kind, Name: workloads[i].name, ContainerImage: record,
				})
			}
		}
	})
	if err != nil {
		return nil, err
	}
	return data, c.applicationScans(ctx, data)
}

func tracked(resources []appresource.Resource, excluded map[string]bool) (workloads []workloadKey, keys []string) {
	for _, resource := range resources {
		wk := workloadKey{namespace: resource.Namespace, kind: strings.ToLower(resource.Kind), name: resource.Name}
		if slices.Contains(trackedKinds, wk.kind) && !excluded[wk.namespace] && len(keys) < imagedata.MaxWorkloadsPerApplication {
			workloads = append(workloads, wk)
			keys = append(keys, imagedata.WorkloadKey(wk.namespace, wk.kind, wk.name))
		}
	}
	return workloads, keys
}

// pulls names the pull secrets of the workloads the repository's versions list: who pulls it, from the stored records.
func (c *Collector) pulls(ctx context.Context, data *RepositoryData) {
	pipe := c.settings.Redis.Pipeline()
	reads := map[WorkloadPull]*goredis.StringCmd{}
	for i := range data.Versions {
		for _, ref := range data.Versions[i].Workloads {
			wk := WorkloadPull{Namespace: ref.Namespace, Kind: ref.Kind, Name: ref.Name}
			if reads[wk] == nil {
				key := imagedata.WorkloadKey(ref.Namespace, ref.Kind, ref.Name)
				reads[wk] = pipe.HGet(ctx, key, imagedata.ContainerField(ref.Container, ref.Init))
			}
		}
	}
	// Best effort: a record that is missing or unreadable only leaves its workload out.
	_, _ = pipe.Exec(ctx)
	for wk, read := range reads {
		if record, _ := decode[imagedata.ContainerImage](read.Val()); len(record.PullSecrets) > constants.DefaultInitValue {
			data.Pulls = append(data.Pulls, WorkloadPullSecrets{WorkloadPull: wk, Secrets: record.PullSecrets})
		}
	}
	slices.SortFunc(data.Pulls, func(a, b WorkloadPullSecrets) int {
		return strings.Compare(a.Namespace+a.Kind+a.Name, b.Namespace+b.Kind+b.Name)
	})
}
