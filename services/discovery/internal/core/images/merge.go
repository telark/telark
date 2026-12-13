package images

import (
	"cmp"
	"slices"
	"strings"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func newPassState(start time.Time, retention time.Duration) *passState {
	nowSec := start.Unix()
	return &passState{
		now:        nowSec,
		hour:       nowSec - nowSec%constants.SecondsPerHour,
		cutoff:     start.Add(-retention).Unix(),
		retention:  retention,
		events:     map[string][]imagedata.DigestEvent{},
		moved:      map[string]bool{},
		movedTo:    map[repoDigest]bool{},
		lastChange: map[string]int64{},
	}
}

// record is the container's state in this pass: the most common spec image and, among its pods, the digest most of them
// run, so a rollout in progress keeps the old digest until the new one holds the majority.
func (a *aggregate) record(wk workloadKey, c *containerAgg) imagedata.ContainerImage {
	specs, digests := map[string]int{}, map[string]int{}
	for sd, n := range c.digests {
		specs[sd.spec] += n
		digests[sd.digest] += n
	}
	spec := topBy(specs, identity, constants.DefaultAddValue)[constants.DefaultInitValue]
	ofSpec := map[string]int{}
	for sd, n := range c.digests {
		if sd.spec == spec {
			ofSpec[sd.digest] += n
		}
	}
	digest := topBy(ofSpec, identity, constants.DefaultAddValue)[constants.DefaultInitValue]
	// Every spec image folded here parsed when its pod was read.
	ref, _ := kimages.ParseReference(spec)
	list := make([]imagedata.DigestPods, constants.DefaultInitValue, imagedata.MaxDigestsPerContainer)
	for _, d := range topBy(digests, identity, imagedata.MaxDigestsPerContainer) {
		list = append(list, imagedata.DigestPods{Digest: d, Pods: digests[d]})
	}
	return imagedata.ContainerImage{
		Container: c.container, Init: c.init, Image: spec, Repository: ref.Repository, Tag: ref.Tag,
		Digest: digest, Local: c.local[digest], Digests: list, Pods: c.pods(), Restarts: c.restarts, OOMKills: c.oomKills,
		Newer: a.newer(ref, c.local[digest], wk), PullSecrets: a.pullSecrets(wk),
	}
}

// newer is the highest version of the same flavor that another workload runs in this pass, as a tag and a count only.
func (a *aggregate) newer(ref kimages.Reference, local bool, wk workloadKey) *imagedata.Newer {
	current, ok := kimages.VersionOf(ref.Tag)
	if local || !ok {
		return nil
	}
	var best *imagedata.Newer
	var bestVersion kimages.Version
	for tag, workloads := range a.tagged[ref.Repository] {
		v, parsed := kimages.VersionOf(tag)
		others := len(workloads)
		if workloads[wk] {
			others--
		}
		if !parsed || v.Flavor != current.Flavor || kimages.Compare(v, current) <= constants.DefaultInitValue ||
			others == constants.DefaultInitValue {
			continue
		}
		if best == nil || cmpVersionTag(v, tag, bestVersion, best.Tag) > constants.DefaultInitValue {
			best, bestVersion = &imagedata.Newer{Tag: tag, Workloads: others}, v
		}
	}
	return best
}

// Equal versions (`1.27` and `v1.27`) order by tag, so the pick does not follow map order.
func cmpVersionTag(v kimages.Version, tag string, w kimages.Version, wtag string) int {
	return cmp.Or(kimages.Compare(v, w), strings.Compare(wtag, tag))
}

// mergeContainer keeps what the stored record knows and records a digest change: a new spec image, or the same
// unpinned tag now resolving to another registry digest (a moved tag). A local config ID never counts as moved.
func (st *passState) mergeContainer(wk workloadKey, stored *imagedata.ContainerImage, fresh imagedata.ContainerImage) imagedata.ContainerImage {
	fresh.FirstSeen, fresh.LastSeen = st.now, st.hour
	if stored == nil {
		return fresh
	}
	fresh.FirstSeen, fresh.PrevDigest, fresh.ChangedAt, fresh.TagMovedAt = stored.FirstSeen, stored.PrevDigest, stored.ChangedAt, stored.TagMovedAt
	ref, _ := kimages.ParseReference(fresh.Image)
	if stored.Image != fresh.Image {
		fresh.PrevDigest, fresh.ChangedAt = stored.Digest, st.now
		st.event(wk, stored, &fresh, false)
	} else if ref.Digest == constants.EmptyString && !stored.Local && !fresh.Local && stored.Digest != fresh.Digest {
		fresh.PrevDigest, fresh.ChangedAt, fresh.TagMovedAt = stored.Digest, st.now, st.now
		st.event(wk, stored, &fresh, true)
	}
	return fresh
}

func (st *passState) event(wk workloadKey, stored, fresh *imagedata.ContainerImage, moved bool) {
	st.events[fresh.Repository] = append(st.events[fresh.Repository], imagedata.DigestEvent{
		At: st.now, Namespace: wk.namespace, Kind: wk.kind, Name: wk.name, Container: fresh.Container,
		Tag: fresh.Tag, From: stored.Digest, To: fresh.Digest, TagMoved: moved,
	})
	st.lastChange[fresh.Repository] = st.now
	if moved {
		st.moved[wk.member()] = true
		st.movedTo[repoDigest{repository: fresh.Repository, digest: fresh.Digest}] = true
	}
}

func (st *passState) freshVersion(repository, digest string, v *versionAgg) imagedata.Version {
	refs := topBy(v.refs, refName, imagedata.MaxWorkloadRefsPerVersion)
	apps, appsTotal := st.versionApplications(v)
	return imagedata.Version{
		Digest: digest, Local: v.local, Tags: topBy(v.tags, identity, imagedata.MaxTagsPerVersion),
		TagMoved:  st.movedTo[repoDigest{repository: repository, digest: digest}],
		FirstSeen: st.now, LastSeen: st.hour, Pods: v.pods, Restarts: v.restarts, OOMKills: v.oomKills,
		Workloads: refs, WorkloadsTotal: len(v.refs), Usage: v.usage.version(),
		Applications: apps, ApplicationsTotal: appsTotal,
	}
}

// mergeVersions folds this pass's versions into the stored ones. A stored version no pod runs any more keeps its record
// with zero pods until the retention passes; a garbled one is dropped.
func (st *passState) mergeVersions(repository string, r *repoAgg, stored map[string]string) map[string]imagedata.Version {
	out := map[string]imagedata.Version{}
	if r != nil {
		for digest, v := range r.versions {
			out[digest] = st.freshVersion(repository, digest, v)
		}
	}
	for digest, raw := range stored {
		s, ok := decode[imagedata.Version](raw)
		if !ok {
			continue
		}
		if f, running := out[digest]; running {
			f.FirstSeen, f.TagMoved = s.FirstSeen, f.TagMoved || s.TagMoved
			f.Tags = mergeTags(f.Tags, s.Tags)
			if st.owners == nil {
				f.Applications, f.ApplicationsTotal = s.Applications, s.ApplicationsTotal
			}
			out[digest] = f
		} else if s.LastSeen >= st.cutoff {
			s.Pods, s.Restarts, s.OOMKills, s.WorkloadsTotal = constants.DefaultInitValue, constants.DefaultInitValue,
				constants.DefaultInitValue, constants.DefaultInitValue
			s.Workloads, s.Tags, s.Usage = []imagedata.WorkloadRef{}, nonNil(s.Tags), nil
			s.Applications, s.ApplicationsTotal = nil, constants.DefaultInitValue
			out[digest] = s
		}
	}
	return out
}

func mergeTags(current, stored []string) []string {
	out := slices.Clone(current)
	for _, tag := range stored {
		if len(out) < imagedata.MaxTagsPerVersion && !slices.Contains(out, tag) {
			out = append(out, tag)
		}
	}
	return out
}

// summarize builds the list row, and names the registry field of its oldest running version (empty when none runs);
// a repository this pass did not see keeps its last namespaces, tags, pull secrets and lastSeen.
func (st *passState) summarize(repository string, r *repoAgg, stored string, versions []imagedata.Version) (imagedata.RepositorySummary, string) {
	old, _ := decode[imagedata.RepositorySummary](stored)
	s := imagedata.RepositorySummary{
		Repository: repository, Versions: len(versions),
		Namespaces: nonNil(old.Namespaces), Tags: nonNil(old.Tags), LastSeen: old.LastSeen,
		LastChangedAt: max(old.LastChangedAt, st.lastChange[repository]), PullSecrets: old.PullSecrets,
	}
	for i := range versions {
		s.TagMoved = s.TagMoved || versions[i].TagMoved
		s.Local = s.Local || versions[i].Local
	}
	if r != nil {
		s.Workloads, s.Pods, s.Restarts, s.OOMKills, s.LastSeen = len(r.workloads), r.pods, r.restarts, r.oomKills, st.hour
		s.Namespaces = topBy(r.namespaces, identity, imagedata.MaxNamespacesPerRepository)
		s.Tags = topBy(r.tags, identity, imagedata.MaxTagsPerVersion)
		s.Applications, s.ApplicationsTotal = st.applications(r, &old)
		s.Usage = r.usage.version()
		s.PullSecrets = topBy(r.pulls, identity, imagedata.MaxPullSecretsPerWorkload)
		slices.Sort(s.PullSecrets)
	}
	oldest := trail(&s, versions)
	if oldest == nil {
		return s, constants.EmptyString
	}
	s.OldestSince = oldest.FirstSeen
	return s, imagedata.RegistryField(repository, oldest.Digest)
}

// trail counts the running versions and, when their tags order them, lines them up from the newest; it returns the
// oldest running version (by first seen when the order is unknown), nil when none runs.
func trail(s *imagedata.RepositorySummary, versions []imagedata.Version) *imagedata.Version {
	ordered := make([]RepositoryVersion, len(versions))
	for i := range versions {
		ordered[i] = RepositoryVersion{Version: versions[i], Running: versions[i].Pods > constants.DefaultInitValue}
	}
	known := order(ordered)
	var running []int
	for i := range ordered {
		if ordered[i].Running {
			running = append(running, i)
		}
	}
	if s.Running = len(running); s.Running == constants.DefaultInitValue {
		return nil
	}
	newest, oldest := running[constants.DefaultInitValue], running[len(running)-constants.DefaultAddValue]
	if !known {
		oldest = slices.MinFunc(running, func(a, b int) int { return cmp.Compare(ordered[a].FirstSeen, ordered[b].FirstSeen) })
		return &ordered[oldest].Version
	}
	s.NewestTag = topTag(ordered[newest].Tags)
	for i := newest; i <= oldest; i++ {
		s.Lineup = append(s.Lineup, ordered[i].Running)
	}
	return &ordered[oldest].Version
}

// topTag is the tag that orders a version, which order found in each one it ranked.
func topTag(tags []string) string {
	best, _ := highest(tags)
	return tags[slices.IndexFunc(tags, func(tag string) bool {
		v, ok := kimages.VersionOf(tag)
		return ok && kimages.Compare(v, best) == constants.DefaultInitValue
	})]
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
