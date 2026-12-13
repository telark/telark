package images

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

// topBy keeps the limit keys with the most pods, ties by name, so a capped list is the same on every replica.
func topBy[K comparable](counts map[K]int, name func(K) string, limit int) []K {
	keys := slices.AppendSeq(make([]K, constants.DefaultInitValue, len(counts)), maps.Keys(counts))
	slices.SortFunc(keys, func(a, b K) int {
		return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(name(a), name(b)))
	})
	return keys[:min(limit, len(keys))]
}

func identity(s string) string { return s }

func refName(r imagedata.WorkloadRef) string {
	return imagedata.WorkloadMember(r.Namespace, r.Kind, r.Name) + imagedata.MemberSeparator + imagedata.ContainerField(r.Container, r.Init)
}

func (wk workloadKey) member() string {
	return imagedata.WorkloadMember(wk.namespace, wk.kind, wk.name)
}

// cappedContainers keeps at most MaxContainersPerWorkload per workload and MaxWorkloadContainers in all, most pods first.
func (a *aggregate) cappedContainers() ([]containerEntry, bool) {
	var all []containerEntry
	for wk, containers := range a.workloads {
		for field, c := range containers {
			all = append(all, containerEntry{workload: wk, field: field, pods: c.pods()})
		}
	}
	slices.SortFunc(all, func(x, y containerEntry) int {
		return cmp.Or(cmp.Compare(y.pods, x.pods), strings.Compare(x.workload.member(), y.workload.member()), strings.Compare(x.field, y.field))
	})
	kept := make([]containerEntry, constants.DefaultInitValue, min(len(all), imagedata.MaxWorkloadContainers))
	perWorkload := map[workloadKey]int{}
	for _, e := range all {
		if len(kept) == imagedata.MaxWorkloadContainers || perWorkload[e.workload] == imagedata.MaxContainersPerWorkload {
			continue
		}
		perWorkload[e.workload]++
		kept = append(kept, e)
	}
	return kept, len(kept) < len(all)
}

// cappedRepositories ranks this pass's repositories by pods and the stored ones it no longer sees last.
func (a *aggregate) cappedRepositories(stored map[string]string) (kept, dropped []string) {
	pods := make(map[string]int, len(a.repos)+len(stored))
	for repo := range stored {
		pods[repo] = constants.DefaultInitValue
	}
	for repo, r := range a.repos {
		pods[repo] = r.pods
	}
	ranked := topBy(pods, identity, len(pods))
	cut := min(len(ranked), imagedata.MaxRepositories)
	return ranked[:cut], ranked[cut:]
}

// cappedVersions keeps the running versions with the most pods, then the most recently seen; only a dropped running one truncates.
func cappedVersions(versions map[string]imagedata.Version) ([]imagedata.Version, bool) {
	all := slices.Collect(maps.Values(versions))
	slices.SortFunc(all, func(x, y imagedata.Version) int {
		return cmp.Or(cmp.Compare(y.Pods, x.Pods), cmp.Compare(y.LastSeen, x.LastSeen), strings.Compare(x.Digest, y.Digest))
	})
	cut := min(len(all), imagedata.MaxVersionsPerRepository)
	return all[:cut], cut < len(all) && all[cut].Pods > constants.DefaultInitValue
}

func (c *containerAgg) pods() int {
	total := constants.DefaultInitValue
	for _, n := range c.digests {
		total += n
	}
	return total
}
