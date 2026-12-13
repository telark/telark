package imageusage_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

const (
	cpu200   = 200
	cpu300   = 300
	mem200   = 200 << 10
	mem300   = 300 << 10
	request  = 128 << 10
	limitCPU = 500
	sixMin   = 6
	twelve   = 12
	thirty   = 30
	config   = "settings"
	secret   = "credentials"
)

func twoReplicas(e *env) (first, second *corev1.Pod) {
	first, second = webPod(one, nginx127, one), webPod(two, nginx127, one)
	e.readings = []metricsv1beta1.PodMetrics{reading(first, cpuLow, "100Mi"), reading(second, "300m", "300Mi")}
	return first, second
}

func TestSampleWritesTheHourOfEachSeriesWhenThePodIndexIsRefreshed(t *testing.T) {
	first, second := webPod(one, nginx127, one), webPod(two, nginx127, one)
	e := newEnv(t, first, second, hpa(nsShop, web))
	twoReplicas(e)
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	s.Sample(t.Context(), at(base, one))
	if got := e.baseHour(t, webSeries(one)); got.Samples != two {
		t.Fatalf("after the first index the hour holds %d samples, want the first tick's 2: the second tick is not written yet",
			got.Samples)
	}
	s.Sample(t.Context(), at(base, sixMin))
	got := e.baseHour(t, webSeries(one))
	want := imageusage.Bucket{
		PodSeconds: sixMin * samples, Samples: sixMin, Pods: two, CPUAvg: cpu200, CPUP95: cpu300, CPUMax: cpu300, MemAvg: mem200,
		MemP95: mem300, MemMax: mem300,
		CPURequest: cpu100, CPULimit: limitCPU, MemRequest: request, MemLimit: limit256, Config: got.Config, Flags: one,
	}
	if got != want {
		t.Errorf("bucket = %+v, want %+v", got, want)
	}
	if members, _ := e.mr.SMembers(imagedata.UsageRepositoryKey(nginx)); len(members) != one || members[none] != webSeries(one) {
		t.Errorf("repository set = %v, want the one series", members)
	}
	if score, err := e.mr.ZScore(imagedata.UsageIndexKey, webSeries(one)); err != nil || int64(score) != at(base, sixMin).Unix() {
		t.Errorf("index score = %v (%v), want the last write", score, err)
	}
	if ttl := e.mr.TTL(imagedata.UsageHourlyKey(webSeries(one))); ttl != hourly {
		t.Errorf("hourly key TTL = %s, want %s", ttl, hourly)
	}
	meta, _ := e.rdb.HGetAll(t.Context(), metaKey).Result()
	if meta[metaLast] != strconv.FormatInt(at(base, sixMin).Unix(),
		decimal) || meta[metricsOn] != yes || meta[metaCapped] != no || meta["series"] != yes {
		t.Errorf("meta = %v", meta)
	}
}

func TestSampleLeavesOutWhatIsNoSeries(t *testing.T) {
	young := webPod(one, nginx127, one)
	young.Status.StartTime = &metav1.Time{Time: at(base, none).Add(-time.Minute)}
	excluded := webPod(two, nginx127, one)
	excluded.Namespace = nsPay
	job := webPod(three, nginx127, one)
	job.OwnerReferences[none].Kind = "Job"
	pending := webPod(four, nginx127, one)
	pending.Status.StartTime = nil
	unresolved := webPod(five, nginx127, one)
	unresolved.Status.ContainerStatuses = nil
	e := newEnv(t, young, excluded, job, pending, unresolved)
	e.excluded = []string{nsPay}
	e.readings = []metricsv1beta1.PodMetrics{reading(young, cpuLow, "100Mi"), reading(excluded, "1", "1Gi"), reading(job, "1", "1Gi")}
	e.sampler().Sample(t.Context(), at(base, none))
	keys := e.mr.Keys()
	if len(keys) != four {
		t.Fatalf("keys = %v, want the young pod's hour, its repository set, the index and the meta", keys)
	}
	if got := e.baseHour(t, webSeries(one)); got.Samples != none || got.PodSeconds != samples {
		t.Errorf("a pod inside its warm-up gave %d samples over %d pod-seconds, want none over 60", got.Samples, got.PodSeconds)
	}
}

func TestSampleCountsRestartsSinceTheLastIndex(t *testing.T) {
	old := webPod(one, nginx127, one)
	old.Status.ContainerStatuses[none].RestartCount = five
	e := newEnv(t, old)
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	if got := e.baseHour(t, webSeries(one)); got.Restarts != none {
		t.Fatalf("the first index counted %d restarts, want none: it only sets the baseline", got.Restarts)
	}
	old.Status.ContainerStatuses[none].RestartCount = five + two
	old.Status.ContainerStatuses[none].LastTerminationState.Terminated = &corev1.ContainerStateTerminated{Reason: "OOMKilled"}
	fresh := webPod(two, nginx127, one)
	fresh.Status.ContainerStatuses[none].RestartCount = three
	err := errors.Join(e.kube.Tracker().Update(corev1.SchemeGroupVersion.WithResource(pods), old, nsShop), e.kube.Tracker().Add(fresh))
	if err != nil {
		t.Fatal(err)
	}
	s.Sample(t.Context(), at(base, sixMin))
	if got := e.baseHour(t, webSeries(one)); got.Restarts != five || got.OOMKills != two {
		t.Errorf("restarts = %d, OOM kills = %d, want 5 (2 more of the old pod, 3 of the new one) and 2", got.Restarts, got.OOMKills)
	}
}

func TestSampleClosesTheHour(t *testing.T) {
	pod := webPod(one, nginx127, two)
	e := newEnv(t, pod)
	e.readings = []metricsv1beta1.PodMetrics{reading(pod, cpuLow, "120Mi")}
	idle := series(three, nsShop, api)
	e.seed(t, idle, span(base-int64(hourly/time.Hour)-five, one, steady(mem100)))
	e.seed(t, webSeries(four), span(base-week, one, steady(mem300)))
	e.seed(t, webSeries(one), span(base-two*enough, enough, steady(mem100)))
	e.seed(t, webSeries(two), span(base-enough+one, enough-one, steady(mem120)))
	e.mr.HSet(imagedata.UsageDailyKey(webSeries(two)), strconv.FormatInt(base/enough, decimal), steady(mem100).Encode())
	stale := strconv.FormatInt(base-int64(hourly/time.Hour)-one, decimal)
	e.mr.HSet(imagedata.UsageHourlyKey(webSeries(two)), stale, steady(mem100).Encode())
	e.mr.HSet(imagedata.ComparisonKey(nsShop, deployment, api), appName, "{}")
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	s.Sample(t.Context(), at(base+one, none))

	closedRollups(t, e, idle, stale)
	closedRecord(t, e)
}

func closedRollups(t *testing.T, e *env, idle, stale string) {
	t.Helper()
	day, ok := e.bucket(t, imagedata.UsageDailyKey(webSeries(two)), base/enough)
	if !ok || day.PodSeconds != podHour+samples || day.Samples != samples+one || day.MemMax != mem120 {
		t.Errorf("day = %+v, want the stored hour plus the closed one", day)
	}
	if e.mr.HGet(imagedata.UsageHourlyKey(webSeries(two)), stale) != "" {
		t.Error("an hour past the retention was kept")
	}
	if members, _ := e.mr.ZMembers(imagedata.UsageIndexKey); slices.Contains(members, idle) {
		t.Error("a series idle for a retention stayed in the index")
	}
	if members, _ := e.mr.SMembers(imagedata.UsageRepositoryKey(nginx)); len(members) != three {
		t.Errorf("repository set = %v, want the idle series gone", members)
	}
}

func closedRecord(t *testing.T, e *env) {
	t.Helper()
	var record imageusage.Comparison
	decodeJSON(t, e.mr.HGet(imagedata.ComparisonKey(nsShop, deployment, web), appName), &record)
	if record.From != digest(one) || record.To != digest(two) || record.Memory.Outcome != higher || record.Memory.Confidence != low ||
		record.Restarts.Outcome != sameAs || record.At != at(base+one,
		none).Unix() || record.Repository != nginx || record.Container != appName {
		t.Errorf("record = %+v, want 1 to 2 with more memory at low confidence (the requests and the config mark changed)", record)
	}
}

func TestClosingTheHourDropsTheRecordOfAContainerWithNothingToCompare(t *testing.T) {
	tests := map[string]func(e *env) *corev1.Pod{
		"no earlier version": func(*env) *corev1.Pod { return nil },
		"too few hours": func(e *env) *corev1.Pod {
			e.mr.HSet(imagedata.UsageHourlyKey(webSeries(one)), strconv.Itoa(base-one), steady(mem100).Encode())
			_, _ = e.mr.ZAdd(imagedata.UsageIndexKey, startHour, webSeries(one))
			return nil
		},
		"two versions at once": func(*env) *corev1.Pod { return webPod(two, nginx125, one) },
		"an index entry that is no series": func(e *env) *corev1.Pod {
			_, _ = e.mr.ZAdd(imagedata.UsageIndexKey, startHour, "garbled")
			return nil
		},
	}
	for name, arrange := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, webPod(one, nginx127, two))
			if other := arrange(e); other != nil {
				if err := e.kube.Tracker().Add(other); err != nil {
					t.Fatal(err)
				}
			}
			key := imagedata.ComparisonKey(nsShop, deployment, web)
			e.mr.HSet(key, appName, "{}")
			s := e.sampler()
			s.Sample(t.Context(), at(base, none))
			s.Sample(t.Context(), at(base+one, none))
			if e.mr.Exists(key) {
				t.Errorf("record kept: %q", e.mr.HGet(key, appName))
			}
		})
	}
}

func TestANewTermCarriesTheHourAnEarlierLeaderWrote(t *testing.T) {
	pod := webPod(one, nginx127, one)
	e := newEnv(t, pod)
	e.readings = []metricsv1beta1.PodMetrics{reading(pod, "300m", "300Mi")}
	earlier := steady(mem100)
	earlier.Samples, earlier.PodSeconds, earlier.Restarts = one, samples, two
	e.mr.HSet(imagedata.UsageHourlyKey(webSeries(one)), strconv.Itoa(base), earlier.Encode())
	s := e.sampler()
	s.Sample(t.Context(), at(base, thirty))
	s.Sample(t.Context(), at(base, thirty+sixMin))
	got := e.baseHour(t, webSeries(one))
	if got.Samples != three || got.PodSeconds != three*samples || got.CPUAvg != (cpu100+two*cpu300)/three ||
		got.MemMax != mem300 || got.Restarts != two {
		t.Errorf("bucket = %+v, want the earlier part merged once with this term's two samples", got)
	}
}

func TestSamplePastTheCapIgnoresNewSeriesAndSaysSoOnce(t *testing.T) {
	e := newEnv(t, webPod(one, nginx127, one), webPod(two, nginx125, two))
	e.maxSeries = one
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	s.Sample(t.Context(), at(base, one))
	if count, _ := e.rdb.ZCard(t.Context(), imagedata.UsageIndexKey).Result(); count != one {
		t.Errorf("%d series stored, want the cap of 1", count)
	}
	if e.mr.HGet(metaKey, metaCapped) != yes || e.log.warned("series cap of 1 reached") != one {
		t.Errorf("capped = %q, warnings = %v", e.mr.HGet(metaKey, metaCapped), e.log.warns)
	}
}

func TestSampleSurvivesWhatItCannotRead(t *testing.T) {
	tests := map[string]struct {
		arrange func(e *env)
		warning string
		keys    int
	}{
		"excluded namespaces": {func(e *env) { e.excludedErr = errInjected }, "usage pod index not refreshed: injected", one},
		"autoscalers":         {func(e *env) { e.failList(hpas) }, "usage pod index not refreshed: list autoscalers: injected", one},
		"pods":                {func(e *env) { e.failList(pods) }, "usage pod index not refreshed: list running pods: injected", one},
		metricsOn: {func(e *env) {
			e.metrics.PrependReactor(list, pods, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errInjected })
		}, "usage sample without metrics: list pod metrics: injected", four},
		"the index": {func(e *env) { e.failOn("zrange", imagedata.UsageIndexKey) }, notWritten, none},
		"a write":   {func(e *env) { e.failOn("hset", imagedata.UsageHourlyKeyPrefix) }, notWritten, one},
		"a carried hour": {func(e *env) { e.failOn("hget", imagedata.UsageHourlyKeyPrefix) },
			notWritten, one},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, webPod(one, nginx127, one))
			tc.arrange(e)
			s := e.sampler()
			s.Sample(t.Context(), at(base, none))
			s.Sample(t.Context(), at(base, one))
			if e.log.warned(tc.warning) == none || len(e.mr.Keys()) != tc.keys {
				t.Errorf("warnings = %q, keys = %v, want %q and %d keys", e.log.warns, e.mr.Keys(), tc.warning, tc.keys)
			}
		})
	}
}

func TestAMetricsOutageIsLoggedOnceAndMarked(t *testing.T) {
	e := newEnv(t, webPod(one, nginx127, one))
	down := true
	e.metrics.PrependReactor(list, pods, func(k8stesting.Action) (bool, runtime.Object, error) { return down, nil, errInjected })
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	s.Sample(t.Context(), at(base, one))
	if e.log.warned("without metrics") != one || e.mr.HGet(metaKey, metricsOn) != no {
		t.Fatalf("warnings = %q, metrics = %q, want one warning and metrics off", e.log.warns, e.mr.HGet(metaKey, metricsOn))
	}
	if got := e.baseHour(t, webSeries(one)); got.PodSeconds != samples || got.Samples != none {
		t.Errorf("bucket = %+v, want the pod's time counted without a sample", got)
	}
	down = false
	s.Sample(t.Context(), at(base, two))
	if e.mr.HGet(metaKey, metricsOn) != yes {
		t.Error("metrics stayed off after the outage")
	}
}

func TestClosingTheHourReportsWhatFails(t *testing.T) {
	tests := map[string]struct{ command, prefix string }{
		"the day's read":     {"hget", imagedata.UsageDailyKeyPrefix},
		"the idle series":    {"zrange", imagedata.UsageIndexKey},
		"the hours to judge": {"hgetall", imagedata.UsageHourlyKeyPrefix},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, webPod(one, nginx127, two))
			e.seed(t, webSeries(one), span(base-enough, enough, steady(mem100)))
			s := e.sampler()
			s.Sample(t.Context(), at(base, none))
			e.failOn(tc.command, tc.prefix)
			s.Sample(t.Context(), at(base+one, none))
			if e.log.warned(notWritten) != one {
				t.Errorf("warnings = %q", e.log.warns)
			}
		})
	}
}

func TestRunSamplesUntilItsTermEndsAndWritesWhatItHolds(t *testing.T) {
	pod := webPod(one, nginx127, one)
	e := newEnv(t, pod)
	e.interval = time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	s := e.sampler()
	go func() {
		s.Run(ctx)
		close(done)
	}()
	deadline := time.After(time.Minute)
	for !e.mr.Exists(metaKey) {
		select {
		case <-deadline:
			t.Fatal("no sample within a minute")
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-deadline:
		t.Fatal("Run did not end with its context")
	}
	if !e.mr.Exists(imagedata.UsageHourlyKey(webSeries(one))) {
		t.Error("the term's hour was not written")
	}
}

func TestRunEndsQuietlyWhenItNeverReachedValkey(t *testing.T) {
	e := newEnv(t)
	e.interval = time.Hour
	e.mr.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	e.sampler().Run(ctx)
	if e.log.warned("usage rollups not written") != one {
		t.Errorf("warnings = %q, want only the failed load", e.log.warns)
	}
}

func TestConfigMarkFollowsTheNamesAPodReads(t *testing.T) {
	plain := webPod(one, nginx127, one)
	wired := webPod(two, nginx125, two)
	wired.Spec.Volumes = []corev1.Volume{
		{VolumeSource: corev1.VolumeSource{ConfigMap: &corev1.ConfigMapVolumeSource{LocalObjectReference: named(config)}}},
		{VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: secret}}},
		{VolumeSource: corev1.VolumeSource{Projected: &corev1.ProjectedVolumeSource{Sources: []corev1.VolumeProjection{
			{ConfigMap: &corev1.ConfigMapProjection{LocalObjectReference: named(config)}},
			{Secret: &corev1.SecretProjection{LocalObjectReference: named(secret)}},
		}}}},
	}
	wired.Spec.Containers[none].EnvFrom = []corev1.EnvFromSource{
		{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: named(config)}},
		{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: named(secret)}},
	}
	wired.Spec.Containers[none].Env = []corev1.EnvVar{
		{Name: "A", ValueFrom: &corev1.EnvVarSource{ConfigMapKeyRef: &corev1.ConfigMapKeySelector{LocalObjectReference: named(config)}}},
		{Name: "B", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{LocalObjectReference: named(secret)}}},
		{Name: "C", Value: "plain"},
	}
	e := newEnv(t, plain, wired)
	e.sampler().Sample(t.Context(), at(base, none))
	if a, b := e.baseHour(t, webSeries(one)).Config, e.baseHour(t, series(two, nsShop, web)).Config; a == b {
		t.Errorf("both pods have the config mark %d, want another one for the pod that reads a ConfigMap and a Secret", a)
	}
}

func TestDecodeBucket(t *testing.T) {
	full := steady(mem100)
	tests := map[string]struct {
		text string
		want imageusage.Bucket
		ok   bool
	}{
		"a full value":                          {full.Encode(), full, true},
		"a value from before a field was added": {"kBw8", imageusage.Bucket{PodSeconds: podHour, Samples: samples}, true},
		"an empty value":                        {"", imageusage.Bucket{}, false},
		"no base64":                             {"%", imageusage.Bucket{}, false},
		"a cut varint":                          {"kA", imageusage.Bucket{}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got, ok := imageusage.DecodeBucket(tc.text); ok != tc.ok || (ok && got != tc.want) {
				t.Errorf("DecodeBucket(%q) = %+v, %t, want %+v, %t", tc.text, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func named(name string) corev1.LocalObjectReference {
	return corev1.LocalObjectReference{Name: name}
}
