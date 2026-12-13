package imageusage_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
	corev1 "k8s.io/api/core/v1"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

const (
	healthKey   = "images:ru:health"
	healthFull  = 100
	ioAbsent    = 29
	gib         = 1 << 30
	mib         = 1 << 20
	leakStepKiB = 1 << 10
	growthKiB   = 10 << 10
	nine        = 9
	seventy     = 70
	eightyFive  = 85
	twoAndHalf  = 2.5
	tenth       = 0.1
	cpu120      = 120
	cpu150      = 150
	mem150      = 150 << 10
	idleCores   = 0.88
	idleGiB     = 0.88
	halfBasis   = 5000
	slowReady   = 150000
	costOOM     = 20
	costHigh    = 15
	costMedium  = 10
	costLow     = 5
	onTrend     = 27
	rising      = 26
)

// busy is an hour of kubelet readings that touches every metric: per replica 100 B/s in, 50 B/s out, 10 and 5
// packets/s, 1 error/s, 2 reads/s and 1 write/s, 10% throttled, one start, one pull and one failed probe.
func busy() imageusage.Extra {
	return imageusage.Extra{
		Samples: samples, Present: presentAll, PageCache: cacheBytes / bytesPerKiB,
		Ephemeral: ephemeralBytes / bytesPerKiB, Volumes: volumeBytes / bytesPerKiB,
		RxBytes: rxPerSecond * hourSec, TxBytes: txPerSecond * hourSec, RxPackets: packetsPerSecond * hourSec,
		TxPackets: packetsPerSecond / two * hourSec, NetErrors: errorsPerSecond * hourSec, ReadOps: readsPerSecond * hourSec,
		WriteOps: writesPerSecond * hourSec, Throttle: tenPercent, Starts: one, StartP50: startMillis, StartP95: startMillis,
		ReadyP50: readyMillis, ReadyP95: readyMillis, Pulls: one, PullP50: pullMillis, ImageBytes: imageBytes, ProbeFailures: one,
	}
}

func (e *env) seedExtra(t *testing.T, id string, from int64, count uint64, extra func(uint64) imageusage.Extra) {
	t.Helper()
	hour := from
	for step := range count {
		e.mr.HSet(imagedata.UsageExtraKey(id), strconv.FormatInt(hour, decimal), extra(step).Encode())
		hour++
	}
}

func every(x imageusage.Extra) func(uint64) imageusage.Extra {
	return func(uint64) imageusage.Extra { return x }
}

type failure struct{ command, prefix string }

func TestCompareAddsTheKubeletMetrics(t *testing.T) {
	e := newEnv(t)
	oversized := func(b *bucket) { b.CPURequest, b.MemRequest = cpu100*decimal, gib/bytesPerKiB }
	e.seed(t, webSeries(one), span(before, enough, steady(mem100)))
	e.seed(t, webSeries(two), span(after, enough, changed(mem100, oversized)))
	noIO := busy()
	noIO.Present = ioAbsent
	e.seedExtra(t, webSeries(one), before, enough, every(busy()))
	e.seedExtra(t, webSeries(two), after, enough, every(noIO))
	e.mr.HSet(imagedata.UsageExtraKey(webSeries(one)), strconv.Itoa(before-one), "not base64!")
	e.mr.HSet(metaKey, "kubelet", yes)
	data := e.compare(t, versions())
	a, b := data.Sides.A, data.Sides.B
	network := imageusage.Network{Reported: true, RxBytes: rxPerSecond, TxBytes: txPerSecond, RxPackets: packetsPerSecond,
		TxPackets: packetsPerSecond / two, Errors: errorsPerSecond, Ratio: two}
	storage := imageusage.Storage{Reported: true, Ephemeral: ephemeralBytes, Volumes: volumeBytes, IOReported: true,
		ReadIOPS: readsPerSecond, WriteIOPS: writesPerSecond}
	startup := imageusage.Startup{Count: enough, StartedP50: four, StartedP95: four, ReadyP50: nine, ReadyP95: nine}
	pulls := imageusage.Pulls{Count: enough, P50: twoAndHalf, ImageBytes: imageBytes}
	sizing := imageusage.RightSizing{CPURequest: cpu120, CPULimit: cpu150, MemoryRequest: mem120 * bytesPerKiB,
		MemoryLimit: mem150 * bytesPerKiB}
	oversizedSizing := sizing
	oversizedSizing.IdleCores, oversizedSizing.IdleGiB = idleCores, idleGiB
	checks := []struct {
		name      string
		got, want any
	}{
		{"network", a.Network, network},
		{"storage", a.Storage, storage},
		{"throttling", a.Throttling, imageusage.Throttling{Reported: true, Ratio: tenth}},
		{"startup", a.Startup, startup},
		{"pulls", a.Pulls, pulls},
		{"probes", a.Probes, imageusage.Probes{Failures: enough, PerPodHour: one}},
		{"memory trend", a.MemoryTrend, imageusage.MemoryTrend{PageCache: cacheBytes}},
		{"right-sizing a", a.RightSizing, &sizing},
		{"right-sizing b", b.RightSizing, &oversizedSizing},
		{"b without IO", []any{b.Storage.IOReported, b.Storage.ReadIOPS}, []any{false, float64(none)}},
		{"kubelet", data.KubeletAvailable, true},
		{"rollout", data.Rollout, &imageusage.Rollout{}},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s = %+v, want %+v", c.name, c.got, c.want)
		}
	}
}

func TestCompareReadsTheRolloutAndTheTrends(t *testing.T) {
	e := newEnv(t)
	leaking := func(step uint64) bucket { return steady(mem100 + step*leakStepKiB) }
	a := hours{}
	hour := int64(before)
	for step := range uint64(rising) {
		a[hour] = leaking(step)
		hour++
	}
	// After two hours side by side the workload goes back to A alone, still on A's line.
	a[before+onTrend] = leaking(onTrend)
	e.seed(t, webSeries(one), a)
	stalledHour := changed(mem100, func(b *bucket) { b.Flags = stalledFlag })
	e.seed(t, webSeries(two), join(span(after, one, stalledHour), span(after+one, one, steady(mem100))))
	e.seedExtra(t, webSeries(one), before, enough, func(step uint64) imageusage.Extra {
		x := busy()
		x.Ephemeral += step * growthKiB
		return x
	})
	data := e.compare(t, versions())
	if want := (imageusage.Rollout{Hours: two, Stalled: true, Rollbacks: one}); data.Rollout == nil || *data.Rollout != want {
		t.Errorf("rollout = %+v, want %+v", data.Rollout, want)
	}
	if trend := data.Sides.A.MemoryTrend; trend.Slope != one || !trend.LikelyLeak {
		t.Errorf("memory trend = %+v, want 1 MiB/hour and a likely leak", trend)
	}
	if growth := data.Sides.A.Storage.EphemeralGrowth; growth != decimal {
		t.Errorf("ephemeral growth = %v, want 10 MiB/hour", growth)
	}
}

func TestCompareAcrossWorkloadsMarksHostNetwork(t *testing.T) {
	e := newEnv(t)
	e.seed(t, series(one, nsPay, web), span(before, one, changed(mem100, func(b *bucket) { b.Flags = hostNetwork })))
	e.seed(t, imagedata.SeriesID(nginx, digest(two), nsShop, deployment, api, appName), span(after, one, steady(mem100)))
	data := e.compare(t, versions())
	if network := data.Sides.A.Network; !network.HostNetwork || network.Reported || data.Rollout != nil {
		t.Errorf("network = %+v, rollout = %+v, want the host network mark and no rollout", network, data.Rollout)
	}
}

func TestCompareShowsEachVersionsHealth(t *testing.T) {
	e := newEnv(t)
	e.seed(t, webSeries(one), span(before, enough, steady(mem100)))
	e.seed(t, webSeries(two), span(after, enough, steady(mem100)))
	stored := imagedata.Health{Score: seventy, Reasons: []string{"restarts"}, At: startHour}
	text, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	e.mr.HSet(healthKey, imagedata.RegistryField(nginx, digest(one)), string(text))
	e.mr.HSet(healthKey, imagedata.RegistryField(nginx, digest(two)), "{broken")
	data := e.compare(t, versions())
	if data.Sides.A.Health == nil || !reflect.DeepEqual(*data.Sides.A.Health, stored) || data.Sides.B.Health != nil {
		t.Errorf("health a = %+v, b = %+v, want a = %+v and none for b", data.Sides.A.Health, data.Sides.B.Health, stored)
	}
}

func TestCompareFailsWhenHealthOrExtrasCannotBeRead(t *testing.T) {
	for name, fail := range map[string]failure{
		"extras": {"hgetall", "images:ru:x:"},
		"health": {"hmget", healthKey},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.seed(t, webSeries(one), span(before, enough, steady(mem100)))
			e.seed(t, webSeries(two), span(after, enough, steady(mem100)))
			e.failOn(fail.command, fail.prefix)
			if _, err := e.sampler().Compare(t.Context(), imageusage.Query{Repository: nginx, A: digest(one), B: digest(two)}); err == nil {
				t.Error("compare answered without its reads")
			}
		})
	}
}

// closeHour samples the web pod at the base hour and at the next one, which closes the base hour and scores it.
func (e *env) closeHour(t *testing.T) map[string]imagedata.Health {
	t.Helper()
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	s.Sample(t.Context(), at(base+one, none))
	out := map[string]imagedata.Health{}
	if !e.mr.Exists(healthKey) {
		return out
	}
	fields, err := e.mr.HKeys(healthKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fields {
		var h imagedata.Health
		decodeJSON(t, e.mr.HGet(healthKey, f), &h)
		out[f] = h
	}
	return out
}

func TestHealthScoresEachVersionAndItsRepository(t *testing.T) {
	cases := map[string]struct {
		bucket  func(*bucket)
		extra   func(*imageusage.Extra)
		score   int
		reasons []string
	}{
		"healthy": {score: healthFull, reasons: []string{}},
		"crashing": {
			bucket:  func(b *bucket) { b.Restarts, b.OOMKills, b.MemP95 = one, one, limit256 },
			extra:   func(x *imageusage.Extra) { x.Throttle, x.ProbeFailures, x.NetDrops = halfBasis, two, hourSec },
			score:   healthFull - costOOM - costHigh - costHigh - costHigh - costMedium - costLow,
			reasons: []string{"oom_kills", "restarts", "memory_near_limit", "cpu_throttled", "probe_failures", "network_errors"},
		},
		"slow and growing": {
			bucket:  func(b *bucket) { b.MemP95, b.Flags = limit256*eightyFive/healthFull, stalledFlag },
			extra:   func(x *imageusage.Extra) { x.Throttle, x.ReadyP95 = tenPercent, slowReady },
			score:   healthFull - costMedium - costLow - costLow - costLow,
			reasons: []string{"rollout_stalled", "memory_near_limit", "cpu_throttled", "slow_start"},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
			e := newEnv(t, pod)
			e.readings = []metricsv1beta1.PodMetrics{reading(pod, cpuLow, "100Mi")}
			b := steady(mem100)
			b.CPURequest, b.CPULimit, b.MemRequest, b.MemLimit = cpu100, limitCPU, request, limit256
			x := busy()
			x.NetErrors, x.ProbeFailures, x.Throttle = none, none, none
			if tc.bucket != nil {
				tc.bucket(&b)
			}
			if tc.extra != nil {
				tc.extra(&x)
			}
			e.seed(t, webSeries(one), span(base-enough+one, enough-one, b))
			e.seedExtra(t, webSeries(one), base-enough+one, enough-one, every(x))
			got := e.closeHour(t)
			version := got[imagedata.RegistryField(nginx, digest(one))]
			if version.Score != tc.score || !slices.Equal(version.Reasons, tc.reasons) || version.At != startHour+hourSec {
				t.Errorf("health = %+v, want %d for %v", version, tc.score, tc.reasons)
			}
			if repository := got[nginx]; repository.Score != tc.score {
				t.Errorf("repository health = %+v, want its one version's", repository)
			}
		})
	}
}

func TestHealthCountsARegressionOnlyForItsVersion(t *testing.T) {
	webNow := onNode(webPod(one, nginx127, two), nodeA, uidOne)
	apiPod := onNode(webPod(one, nginx127, three), nodeA, uidTwo)
	apiPod.Name, apiPod.OwnerReferences[none].Name = "api-h3-1", "api-h3"
	e := newEnv(t, webNow, apiPod)
	e.readings = []metricsv1beta1.PodMetrics{reading(webNow, cpuLow, "140Mi"), reading(apiPod, cpuLow, "100Mi")}
	e.seed(t, webSeries(one), span(base-two*enough, enough, steady(mem100)))
	e.seed(t, webSeries(two), span(base-enough+one, enough-one, changed(mem140, func(b *bucket) { b.Restarts = one })))
	e.seed(t, series(three, nsShop, api), span(base-enough+one, enough-one, steady(mem100)))
	got := e.closeHour(t)
	web, other := got[imagedata.RegistryField(nginx, digest(two))], got[imagedata.RegistryField(nginx, digest(three))]
	if !slices.Contains(web.Reasons, "memory_regression") || !slices.Contains(web.Reasons, "restart_regression") || web.Score >= healthFull {
		t.Errorf("web health = %+v, want the memory and restart regressions", web)
	}
	if slices.Contains(other.Reasons, "memory_regression") {
		t.Errorf("api health = %+v, want no regression of another version", other)
	}
}

func TestHealthWithoutAMemoryLimit(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	pod.Spec.Containers[none].Resources = corev1.ResourceRequirements{}
	e := newEnv(t, pod)
	b := steady(mem100)
	b.MemLimit = none
	e.seed(t, webSeries(one), span(base-enough+one, enough-one, b))
	got := e.closeHour(t)
	if got[nginx].Score != healthFull || got[nginx].CPU != nil || got[nginx].Memory != nil {
		t.Errorf("health = %+v, want full without a limit to be near, and no spread of the repository", got[nginx])
	}
	version := got[imagedata.RegistryField(nginx, digest(one))]
	cpu, memory := imagedata.Spread{Median: cpu100, P95: cpu100}, imagedata.Spread{Median: mem100 * bytesPerKiB, P95: mem100 * bytesPerKiB}
	if version.CPU == nil || *version.CPU != cpu || version.Memory == nil || *version.Memory != memory {
		t.Errorf("version spread = %+v and %+v, want %+v and %+v", version.CPU, version.Memory, cpu, memory)
	}
}

func TestHealthWritesFailLoudly(t *testing.T) {
	for name, fail := range map[string]failure{
		"read":  {"hmget", "images:ru:x:"},
		"write": {"del", healthKey},
	} {
		t.Run(name, func(t *testing.T) {
			pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
			e := newEnv(t, pod)
			e.seed(t, webSeries(one), span(base-enough+one, enough-one, steady(mem100)))
			e.failOn(fail.command, fail.prefix)
			e.closeHour(t)
			if e.log.warned(notWritten) != one {
				t.Errorf("warnings = %v, want the failed health write", e.log.warns)
			}
		})
	}
}

func TestALeaderCarriesTheExtraOfItsFirstHour(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	e := newEnv(t, pod)
	earlier := imageusage.Extra{Starts: one, StartP50: startMillis, StartP95: startMillis, ImageBytes: imageBytes}
	e.mr.HSet(imagedata.UsageExtraKey(webSeries(one)), strconv.Itoa(base), earlier.Encode())
	e.sampler().Sample(t.Context(), at(base, thirty))
	if got, _ := e.extraHour(t, webSeries(one)); got != earlier {
		t.Errorf("extra = %+v, want the earlier leader's %+v", got, earlier)
	}
}

func TestComparePoolsTheExtrasOfEveryReplica(t *testing.T) {
	e := newEnv(t)
	e.seed(t, series(one, nsShop, web), span(before, one, steady(mem100)))
	e.seed(t, series(one, nsPay, web), span(before, one, steady(mem100)))
	e.seed(t, imagedata.SeriesID(nginx, digest(two), nsShop, deployment, api, appName), span(after, one, steady(mem100)))
	louder := busy()
	louder.RxBytes *= three
	e.seedExtra(t, series(one, nsShop, web), before, one, every(busy()))
	e.seedExtra(t, series(one, nsPay, web), before, one, every(louder))
	e.mr.HSet(imagedata.UsageExtraKey(series(one, nsPay, web)), "hour", busy().Encode())
	if got := e.compare(t, versions()).Sides.A.Network.RxBytes; got != two*rxPerSecond {
		t.Errorf("rx = %v B/s, want the two replicas' mean", got)
	}
}
