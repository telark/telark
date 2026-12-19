package images

import (
	"slices"
	"strings"

	imagedata "github.com/telark/telark/internal/api/images"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/internal/kcore/resources/workload"
	"github.com/telark/telark/services/discovery/internal/constants"
	corev1 "k8s.io/api/core/v1"
)

// Only these kinds get per-workload records and tag-move detection: a Job's pods would add one key per CronJob run.
var trackedKinds = []string{constants.ImagesKindDeployment, constants.ImagesKindStatefulSet, constants.ImagesKindDaemonSet}

func newAggregate(excluded []string) *aggregate {
	a := &aggregate{
		excluded:  make(map[string]bool, len(excluded)),
		repos:     map[string]*repoAgg{},
		workloads: map[workloadKey]map[string]*containerAgg{},
		tagged:    map[string]map[string]map[workloadKey]bool{},
		pulls:     map[workloadKey]map[string]int{},
		parsed:    map[string]parsedRef{},
	}
	for _, ns := range excluded {
		a.excluded[ns] = true
	}
	return a
}

func (a *aggregate) addPage(pods []corev1.Pod) error {
	for i := range pods {
		if !a.excluded[pods[i].Namespace] {
			a.addPod(&pods[i])
		}
	}
	return nil
}

func (a *aggregate) addPod(pod *corev1.Pod) {
	kind, name, _ := workload.PodController(pod)
	wk := workloadKey{namespace: pod.Namespace, kind: strings.ToLower(kind), name: name}
	a.pods += constants.DefaultAddValue
	a.pull(wk, pod)
	for _, o := range kimages.ObservePod(pod) {
		a.containers += constants.DefaultAddValue
		ref, ok := a.parse(o.Image)
		if !ok || !o.Resolved {
			a.unresolved += constants.DefaultAddValue
			continue
		}
		a.addRepository(pod, wk, &o, ref)
		if slices.Contains(trackedKinds, wk.kind) {
			a.addContainer(wk, &o)
		}
	}
}

func (a *aggregate) parse(image string) (kimages.Reference, bool) {
	p, seen := a.parsed[image]
	if !seen {
		p.ref, p.ok = kimages.ParseReference(image)
		a.parsed[image] = p
	}
	return p.ref, p.ok
}

func (a *aggregate) addRepository(pod *corev1.Pod, wk workloadKey, o *kimages.Observation, ref kimages.Reference) {
	r := a.repos[ref.Repository]
	if r == nil {
		r = &repoAgg{
			versions: map[string]*versionAgg{}, namespaces: map[string]int{}, tags: map[string]int{},
			workloads: map[workloadKey]bool{}, pulls: map[string]int{},
		}
		a.repos[ref.Repository] = r
	}
	v := r.versions[o.ID.Digest]
	if v == nil {
		v = &versionAgg{local: o.ID.Local, tags: map[string]int{}, refs: map[imagedata.WorkloadRef]int{}}
		r.versions[o.ID.Digest] = v
	}
	if r.lastPod != pod.UID {
		r.lastPod = pod.UID
		r.pods += constants.DefaultAddValue
		r.namespaces[pod.Namespace] += constants.DefaultAddValue
		for _, secret := range pod.Spec.ImagePullSecrets {
			r.pulls[secret.Name] += constants.DefaultAddValue
		}
	}
	if v.lastPod != pod.UID {
		v.lastPod = pod.UID
		v.pods += constants.DefaultAddValue
	}
	oom := count(o.OOMKilled)
	r.workloads[wk] = true
	r.restarts += o.Restarts
	r.oomKills += oom
	v.restarts += o.Restarts
	v.oomKills += oom
	a.measure(pod, o.Container, o.Init, &v.usage, &r.usage)
	v.refs[imagedata.WorkloadRef{Namespace: wk.namespace, Kind: wk.kind, Name: wk.name, Container: o.Container, Init: o.Init}]++
	if ref.Tag != constants.EmptyString {
		r.tags[ref.Tag]++
		v.tags[ref.Tag]++
		a.tag(ref.Repository, ref.Tag, wk)
	}
}

func (a *aggregate) tag(repository, tag string, wk workloadKey) {
	tags := a.tagged[repository]
	if tags == nil {
		tags = map[string]map[workloadKey]bool{}
		a.tagged[repository] = tags
	}
	if tags[tag] == nil {
		tags[tag] = map[workloadKey]bool{}
	}
	tags[tag][wk] = true
}

func (a *aggregate) addContainer(wk workloadKey, o *kimages.Observation) {
	containers := a.workloads[wk]
	if containers == nil {
		containers = map[string]*containerAgg{}
		a.workloads[wk] = containers
	}
	field := imagedata.ContainerField(o.Container, o.Init)
	c := containers[field]
	if c == nil {
		c = &containerAgg{container: o.Container, init: o.Init, digests: map[specDigest]int{}, local: map[string]bool{}}
		containers[field] = c
	}
	c.digests[specDigest{spec: o.Image, digest: o.ID.Digest}]++
	c.local[o.ID.Digest] = o.ID.Local
	c.restarts += o.Restarts
	c.oomKills += count(o.OOMKilled)
}

func count(b bool) int {
	if b {
		return constants.DefaultAddValue
	}
	return constants.DefaultInitValue
}
