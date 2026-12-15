package imageusage

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"math"
	"slices"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/messages"
	kimages "github.com/telark/telark/internal/kcore/images"
	"github.com/telark/telark/internal/kcore/resources/workload"
	"github.com/telark/telark/services/discovery/internal/constants"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

// A Job's pods would add one series per CronJob run, as in the inventory.
var trackedKinds = []string{constants.ImagesKindDeployment, constants.ImagesKindStatefulSet, constants.ImagesKindDaemonSet}

func New(settings Settings) *Sampler {
	return &Sampler{settings: settings}
}

// Run samples for one leadership term and writes what it holds when the term ends.
func (s *Sampler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.settings.Interval)
	defer ticker.Stop()
	s.pods, s.known, s.previous, s.events, s.timed = nil, nil, nil, nil, nil
	for {
		s.Sample(ctx, time.Now())
		select {
		case <-ctx.Done():
			s.stop(ctx)
			return
		case <-ticker.C:
		}
	}
}

func (s *Sampler) stop(ctx context.Context) {
	if s.known == nil {
		return
	}
	last, cancel := context.WithTimeout(context.WithoutCancel(ctx), constants.UsageFlushTimeout)
	defer cancel()
	s.warn(constants.WarnImagesUsageWrite, s.flush(last, time.Now(), false))
}

func (s *Sampler) warn(format messages.Message, err error) {
	if err != nil {
		s.settings.Logger.Warn(fmt.Sprintf(string(format), err))
	}
}

// Sample takes one reading. Rollups are written when the pod index is refreshed and when the hour ends, so a
// crash loses at most the index interval.
func (s *Sampler) Sample(ctx context.Context, now time.Time) {
	ctx, cancel := context.WithTimeout(ctx, constants.UsageSampleTimeout)
	defer cancel()
	hour := now.Unix() / constants.SecondsPerHour
	if s.known == nil {
		if err := s.load(ctx); err != nil {
			s.warn(constants.WarnImagesUsageWrite, err)
			return
		}
		// The term starts inside an hour another leader may have written: its bucket is carried, not replaced.
		s.hour, s.carry, s.series = hour, true, map[string]*accumulator{}
	}
	if hour != s.hour {
		s.warn(constants.WarnImagesUsageWrite, s.flush(ctx, now, true))
		s.hour, s.carry, s.capped, s.series = hour, false, false, map[string]*accumulator{}
	}
	refreshed := s.refresh(ctx, now)
	readings, err := s.readings(ctx)
	if (err != nil) != s.blind {
		s.blind = err != nil
		s.warn(constants.WarnImagesUsageMetrics, err)
	}
	nodes, heard := s.readKubelets(ctx, now)
	s.tick(now, readings, nodes)
	if refreshed {
		s.warn(constants.WarnImagesUsageWrite, s.flush(ctx, now, false))
	}
	// Best effort: with Valkey down the readers see lastSampleAt go stale instead.
	s.settings.Redis.HSet(ctx, imagedata.UsageMetaKey, constants.UsageMetaLastSample, now.Unix(), constants.UsageMetaMetrics, err == nil,
		constants.UsageMetaKubelet, heard, constants.UsageMetaCapped, s.capped, constants.UsageMetaSeries, len(s.known))
}

func (s *Sampler) load(ctx context.Context) error {
	stored, err := s.settings.Redis.ZRangeWithScores(ctx, imagedata.UsageIndexKey, constants.DefaultInitValue, constants.DefaultReturnValue).Result()
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesUsageStore), err)
	}
	s.known = make(map[string]int64, len(stored))
	for _, z := range stored {
		if id, ok := z.Member.(string); ok {
			s.known[id] = int64(z.Score)
		}
	}
	return nil
}

// refresh lists the Running pods again once the index is older than its interval. A failed listing keeps the
// index it had, so restarts are counted against the last complete view.
func (s *Sampler) refresh(ctx context.Context, now time.Time) bool {
	if s.pods != nil && now.Sub(s.indexed) < constants.UsageIndexInterval {
		return false
	}
	fresh, err := s.index(ctx)
	if err != nil {
		s.warn(constants.WarnImagesUsageIndex, err)
		return false
	}
	s.countRestarts(fresh)
	s.timeStarts(fresh)
	s.warn(constants.WarnImagesUsageEvents, s.readEvents(ctx, fresh))
	s.pods, s.indexed = fresh, now
	return true
}

func (s *Sampler) index(ctx context.Context) (map[types.NamespacedName]*podInfo, error) {
	excluded, err := s.settings.Excluded(ctx)
	if err != nil {
		return nil, err
	}
	flags, err := s.workloadFlags(ctx)
	if err != nil {
		return nil, err
	}
	fresh := map[types.NamespacedName]*podInfo{}
	err = kimages.ListRunningPods(ctx, s.settings.Kube, constants.UsagePodPageSize, func(pods []corev1.Pod) error {
		for i := range pods {
			if !slices.Contains(excluded, pods[i].Namespace) {
				indexPod(fresh, &pods[i], flags)
			}
		}
		return nil
	})
	return fresh, err
}

// workloadFlags marks the workloads an autoscaler sizes and the Deployments whose rollout stalled.
func (s *Sampler) workloadFlags(ctx context.Context) (map[workloadKey]uint64, error) {
	scalers, err := s.settings.Kube.AutoscalingV2().HorizontalPodAutoscalers(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesUsagePods), err)
	}
	flags := make(map[workloadKey]uint64, len(scalers.Items))
	for i := range scalers.Items {
		target := scalers.Items[i].Spec.ScaleTargetRef
		flags[workloadKey{namespace: scalers.Items[i].Namespace, kind: strings.ToLower(target.Kind), name: target.Name}] |= constants.UsageFlagHPA
	}
	deployments, err := s.settings.Kube.AppsV1().Deployments(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesUsageDeploys), err)
	}
	for i := range deployments.Items {
		if stalled(&deployments.Items[i]) {
			flags[workloadKey{namespace: deployments.Items[i].Namespace, kind: constants.ImagesKindDeployment, name: deployments.Items[i].Name}] |=
				constants.UsageFlagStalled
		}
	}
	return flags, nil
}

func stalled(d *appsv1.Deployment) bool {
	return slices.ContainsFunc(d.Status.Conditions, func(c appsv1.DeploymentCondition) bool {
		return c.Type == appsv1.DeploymentProgressing && c.Status == corev1.ConditionFalse && c.Reason == constants.UsageProgressDeadline
	})
}

func indexPod(fresh map[types.NamespacedName]*podInfo, pod *corev1.Pod, flags map[workloadKey]uint64) {
	kind, name, _ := workload.PodController(pod)
	wk := workloadKey{namespace: pod.Namespace, kind: strings.ToLower(kind), name: name}
	if !slices.Contains(trackedKinds, wk.kind) || pod.Status.StartTime == nil {
		return
	}
	info := &podInfo{
		uid: pod.UID, host: pod.Status.HostIP, hostNetwork: pod.Spec.HostNetwork, created: pod.CreationTimestamp.Time,
		ready: readySince(pod), started: pod.Status.StartTime.Unix(), only: onlyContainer(&pod.Spec),
		containers: map[string]*containerInfo{},
	}
	specs := make(map[string]*corev1.Container, len(pod.Spec.Containers))
	for i := range pod.Spec.Containers {
		specs[pod.Spec.Containers[i].Name] = &pod.Spec.Containers[i]
	}
	base := Bucket{Config: configMark(&pod.Spec), Flags: flags[wk]}
	if pod.Spec.HostNetwork {
		base.Flags |= constants.UsageFlagHostNetwork
	}
	running := runningSince(pod)
	for _, o := range kimages.ObservePod(pod) {
		ref, ok := kimages.ParseReference(o.Image)
		if o.Init || !ok || !o.Resolved {
			continue
		}
		info.containers[o.Container] = &containerInfo{
			id:         imagedata.SeriesID(ref.Repository, o.ID.Digest, wk.namespace, wk.kind, wk.name, o.Container),
			repository: ref.Repository, restarts: o.Restarts, oom: o.OOMKilled, running: running[o.Container],
			baseline: withResources(base, &specs[o.Container].Resources),
		}
	}
	if len(info.containers) > constants.DefaultInitValue {
		fresh[types.NamespacedName{Namespace: pod.Namespace, Name: pod.Name}] = info
	}
}

// onlyContainer names the container of a pod that runs a single one, and is empty for a pod with a sidecar or a
// debug container. Other init containers end before it starts.
func onlyContainer(spec *corev1.PodSpec) string {
	sidecar := slices.ContainsFunc(spec.InitContainers, func(c corev1.Container) bool {
		return c.RestartPolicy != nil && *c.RestartPolicy == corev1.ContainerRestartPolicyAlways
	})
	if sidecar || len(spec.Containers) != constants.DefaultAddValue || len(spec.EphemeralContainers) > constants.DefaultInitValue {
		return constants.EmptyString
	}
	return spec.Containers[constants.DefaultInitValue].Name
}

func withResources(base Bucket, r *corev1.ResourceRequirements) Bucket {
	base.CPURequest, base.CPULimit = milli(r.Requests.Cpu()), milli(r.Limits.Cpu())
	base.MemRequest, base.MemLimit = kib(r.Requests.Memory()), kib(r.Limits.Memory())
	return base
}

func milli(q *resource.Quantity) uint64 {
	return uint64(max(q.MilliValue(), constants.DefaultInitValue))
}

func kib(q *resource.Quantity) uint64 {
	return uint64(max(q.Value(), constants.DefaultInitValue)) / constants.UsageBytesPerKiB
}

// configMark names the ConfigMaps and Secrets a pod reads, whatever their order: a change of one of these names
// between two versions lowers a verdict's confidence. A change of their content leaves it as it is.
func configMark(spec *corev1.PodSpec) uint64 {
	refs := make([]string, constants.DefaultInitValue, len(spec.Volumes)+len(spec.Containers))
	for i := range spec.Volumes {
		refs = append(refs, volumeRefs(&spec.Volumes[i])...)
	}
	for i := range spec.Containers {
		refs = append(refs, envRefs(&spec.Containers[i])...)
	}
	slices.Sort(refs)
	hash := fnv.New32a()
	// A hash.Hash never fails a write.
	_, _ = hash.Write([]byte(strings.Join(slices.Compact(refs), constants.SpaceSeparator)))
	return uint64(hash.Sum32()) & constants.UsageConfigMarkMask
}

func volumeRefs(v *corev1.Volume) []string {
	var refs []string
	if v.ConfigMap != nil {
		refs = append(refs, v.ConfigMap.Name)
	}
	if v.Secret != nil {
		refs = append(refs, v.Secret.SecretName)
	}
	if v.Projected != nil {
		for _, source := range v.Projected.Sources {
			if source.ConfigMap != nil {
				refs = append(refs, source.ConfigMap.Name)
			}
			if source.Secret != nil {
				refs = append(refs, source.Secret.Name)
			}
		}
	}
	return refs
}

func envRefs(c *corev1.Container) []string {
	var refs []string
	for _, from := range c.EnvFrom {
		if from.ConfigMapRef != nil {
			refs = append(refs, from.ConfigMapRef.Name)
		}
		if from.SecretRef != nil {
			refs = append(refs, from.SecretRef.Name)
		}
	}
	for _, env := range c.Env {
		if env.ValueFrom != nil && env.ValueFrom.ConfigMapKeyRef != nil {
			refs = append(refs, env.ValueFrom.ConfigMapKeyRef.Name)
		}
		if env.ValueFrom != nil && env.ValueFrom.SecretKeyRef != nil {
			refs = append(refs, env.ValueFrom.SecretKeyRef.Name)
		}
	}
	return refs
}

// countRestarts adds what each container restarted since the last index. The first index of a term only sets
// the baseline; a pod that is new since then counts every restart it has.
func (s *Sampler) countRestarts(fresh map[types.NamespacedName]*podInfo) {
	if s.pods == nil {
		return
	}
	for key, info := range fresh {
		for name, c := range info.containers {
			delta := c.restarts
			if old := s.pods[key]; old != nil && old.containers[name] != nil {
				delta -= old.containers[name].restarts
			}
			acc := s.accumulate(c)
			if delta <= constants.DefaultInitValue || acc == nil {
				continue
			}
			acc.restarts += uint64(delta)
			if c.oom {
				acc.oomKills += uint64(delta)
			}
		}
	}
}

// accumulate returns nil for a series past the cap: Valkey never evicts, so a new series waits for an old one
// to leave the index.
func (s *Sampler) accumulate(c *containerInfo) *accumulator {
	if acc := s.series[c.id]; acc != nil {
		acc.info = c
		return acc
	}
	if _, ok := s.known[c.id]; !ok {
		if len(s.known) >= s.settings.MaxSeries {
			if !s.capped {
				s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnImagesUsageSeriesIgnored), s.settings.MaxSeries))
			}
			s.capped = true
			return nil
		}
		s.known[c.id] = constants.DefaultInitValue
	}
	acc := &accumulator{info: c}
	s.series[c.id] = acc
	return acc
}

func readySince(pod *corev1.Pod) time.Time {
	for _, c := range pod.Status.Conditions {
		if c.Type == corev1.PodReady && c.Status == corev1.ConditionTrue {
			return c.LastTransitionTime.Time
		}
	}
	return time.Time{}
}

func runningSince(pod *corev1.Pod) map[string]time.Time {
	out := make(map[string]time.Time, len(pod.Status.ContainerStatuses))
	for _, status := range pod.Status.ContainerStatuses {
		if status.State.Running != nil {
			out[status.Name] = status.State.Running.StartedAt.Time
		}
	}
	return out
}

func (s *Sampler) readings(ctx context.Context) (map[types.NamespacedName]map[string]usage, error) {
	list, err := s.settings.Metrics.MetricsV1beta1().PodMetricses(metav1.NamespaceAll).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesUsageMetrics), err)
	}
	out := make(map[types.NamespacedName]map[string]usage, len(list.Items))
	for i := range list.Items {
		containers := make(map[string]usage, len(list.Items[i].Containers))
		for _, c := range list.Items[i].Containers {
			containers[c.Name] = usage{cpu: clamp(milli(c.Usage.Cpu())), mem: clamp(kib(c.Usage.Memory()))}
		}
		out[types.NamespacedName{Namespace: list.Items[i].Namespace, Name: list.Items[i].Name}] = containers
	}
	return out, nil
}

func clamp(v uint64) uint32 {
	return uint32(min(v, math.MaxUint32))
}

// tick counts every indexed pod as running for one interval, and keeps its reading once the pod is past its
// warm-up, when start-up work no longer shapes it.
func (s *Sampler) tick(now time.Time, readings map[types.NamespacedName]map[string]usage, nodes map[types.NamespacedName]*nodeReading) {
	seconds := uint64(s.settings.Interval.Seconds())
	for key, info := range s.pods {
		warm := now.Unix()-info.started >= int64(constants.UsageWarmup/time.Second)
		for name, c := range info.containers {
			acc := s.accumulate(c)
			if acc == nil {
				continue
			}
			acc.podSeconds += seconds
			acc.current++
			if !warm {
				continue
			}
			if reading, ok := readings[key][name]; ok {
				acc.cpu, acc.mem = append(acc.cpu, reading.cpu), append(acc.mem, reading.mem)
			}
			acc.extra.addReading(nodes[key], name)
		}
	}
	for _, acc := range s.series {
		acc.pods, acc.current = max(acc.pods, acc.current), constants.DefaultInitValue
	}
}

func parseSeries(id string) (series, bool) {
	var out series
	rest := id
	for _, part := range []*string{&out.repository, &out.digest, &out.workload.namespace, &out.workload.kind, &out.workload.name} {
		var ok bool
		if *part, rest, ok = strings.Cut(rest, imagedata.SeriesSeparator); !ok {
			return series{}, false
		}
	}
	out.container = rest
	return out, !strings.Contains(rest, imagedata.SeriesSeparator)
}

func pipeline(ctx context.Context, rdb *goredis.Client, count int, queue func(pipe goredis.Pipeliner, i int)) error {
	for start := constants.DefaultInitValue; start < count; start += constants.UsageBatch {
		pipe := rdb.Pipeline()
		for i := start; i < min(start+constants.UsageBatch, count); i++ {
			queue(pipe, i)
		}
		if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, goredis.Nil) {
			return fmt.Errorf(string(constants.ErrImagesUsageStore), err)
		}
	}
	return nil
}
