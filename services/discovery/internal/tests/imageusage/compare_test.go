package imageusage_test

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
)

const (
	memory       = "memory"
	cpu          = "cpu"
	restarts     = "restarts"
	before       = base - 2*enough
	after        = base - enough
	mem80        = 80 << 10
	mem105       = 105 << 10
	mem140       = 140 << 10
	mem160       = 160 << 10
	twenty       = 20.0
	tierBefore   = 1
	tierTogether = 2
	tierCross    = 3
	webRef       = "shop/deployment/web/app"
	bytesPerKiB  = 1024
	resources    = "resources_changed"
	replicas     = "replicas_changed"
	configRefs   = "config_changed"
	autoscaler   = "hpa_active"
	notEnough    = "not_enough_data"
	alignedDay   = "day"
	insideSpread = 16.67
	doubled      = 100
	tripled      = 200
	pooled       = 20
	tooLong      = 256
	hgetall      = "hgetall"
)

func changed(memKiB uint64, change func(*bucket)) bucket {
	b := steady(memKiB)
	change(&b)
	return b
}

// alternate fills count hours with two buckets in turn, so a side has a spread.
func alternate(from int64, count int, even, odd bucket) hours {
	out := span(from, count, even)
	for i := one; i < count; i += two {
		out[from+int64(i)] = odd
	}
	return out
}

func TestCompareBeforeAndAfter(t *testing.T) {
	a := span(before, enough, steady(mem100))
	judged(t, map[string]judgment{
		"a 20% memory rise with nothing else changed": {a, span(after, enough, steady(mem120)), memory, higher, high, twenty, []string{}},
		"the same rise under another memory limit": {a, span(after, enough, changed(mem120, func(b *bucket) { b.MemLimit = limit512 })),
			memory, higher, low, twenty, []string{resources, "memory_limit_differs"}},
		"less memory":                  {a, span(after, enough, steady(mem80)), memory, lower, high, -twenty, []string{}},
		"a change under the threshold": {a, span(after, enough, steady(mem105)), memory, sameAs, high, five, []string{}},
		"a change inside the spread": {alternate(before, enough, steady(mem100), steady(mem140)), alternate(after, enough,
			steady(mem120), steady(mem160)),
			memory, sameAs, high, insideSpread, []string{}},
		"nothing measured before": {span(before, enough, steady(none)), span(after, enough, steady(mem120)), memory, sameAs, high,
			none, []string{}},
		"23 hours before": {span(before, enough-one, steady(mem100)), span(after, enough, steady(mem120)), memory, tooFew,
			noVerdict, none, []string{notEnough}},
		"hours without a reading": {a, span(after, enough, changed(mem120, func(b *bucket) { b.Samples = none })),
			memory, tooFew, noVerdict, none, []string{notEnough}},
		"CPU never passes medium": {a, span(after, enough, changed(mem100, func(b *bucket) { b.CPUAvg = cpu100 * two })),
			cpu, higher, medium, doubled, []string{"no_traffic_signal"}},
		"other requests": {a, span(after, enough, changed(mem120, func(b *bucket) { b.CPURequest = one })),
			memory, higher, medium, twenty, []string{resources}},
		"more replicas": {a, span(after, enough, changed(mem120, func(b *bucket) { b.Pods = two })),
			memory, higher, medium, twenty, []string{replicas}},
		"another ConfigMap": {a, span(after, enough, changed(mem120, func(b *bucket) { b.Config = five })),
			memory, higher, medium, twenty, []string{configRefs}},
		"an autoscaler compares the total CPU": {a, span(after, enough, changed(mem100, func(b *bucket) { b.Flags, b.Pods = one, three })),
			cpu, higher, low, tripled, []string{replicas, autoscaler, "no_traffic_signal"}},
		"everything changed stays low": {a, span(after, enough, changed(mem120, func(b *bucket) {
			b.Flags, b.Pods, b.Config, b.MemLimit = one, three, five, limit512
		})), memory, higher, low, twenty, []string{resources, replicas, configRefs, autoscaler, "memory_limit_differs"}},
	})
}

func TestCompareRestartsBeforeAndAfter(t *testing.T) {
	a := span(before, enough, steady(mem100))
	judged(t, map[string]judgment{
		"restarts rose": {a, span(after, enough, changed(mem100, func(b *bucket) { b.Restarts = one })),
			restarts, higher, high, none, []string{}},
		"OOM kills rose": {a, span(after, enough, changed(mem100, func(b *bucket) { b.Restarts, b.OOMKills = one, one })),
			restarts, higher, high, none, []string{"oom_kills"}},
		"restarts fell": {span(before, enough, changed(mem100, func(b *bucket) { b.Restarts = one })), span(after, enough, steady(mem100)),
			restarts, lower, high, none, []string{}},
		"two restarts are no trend": {a, join(span(after, enough, steady(mem100)), span(after, two, changed(mem100,
			func(b *bucket) { b.Restarts = one }))),
			restarts, sameAs, high, none, []string{}},
		"restarts without pod time": {a, span(after, enough, changed(mem100, func(b *bucket) { b.Restarts, b.PodSeconds = one, none })),
			restarts, sameAs, high, none, []string{}},
		"restarts on too few hours": {span(before, one, steady(mem100)), span(after, enough, steady(mem100)), restarts, tooFew,
			noVerdict, none,
			[]string{notEnough}},
	})
}

func judged(t *testing.T, tests map[string]judgment) {
	t.Helper()
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.seed(t, webSeries(one), tc.a)
			e.seed(t, webSeries(two), tc.b)
			data := e.compare(t, versions())
			got := verdict(t, data, tc.metric)
			if data.Tier != tierBefore || got.Outcome != tc.outcome || got.Confidence != tc.confidence || got.ChangePercent != tc.change ||
				!slices.Equal(got.Reasons, tc.reasons) {
				t.Errorf("tier %d, verdict %+v, want tier 1, %s at %s confidence, %v%%, reasons %v", data.Tier, got, tc.outcome,
					tc.confidence,
					tc.change, tc.reasons)
			}
		})
	}
}

func TestCompareAlignsTheWindows(t *testing.T) {
	const half = enough / 2
	tests := map[string]struct {
		a, b    hours
		aligned string
		hoursA  int
		tier    int
	}{
		"the same hours of the week": {span(base-week-enough, enough, steady(mem100)), span(after, enough, steady(mem120)), "week",
			enough, tierBefore},
		"the same hours of the day": {span(before-five, enough+five, steady(mem100)), span(after, enough, steady(mem120)),
			alignedDay, enough + five, tierBefore},
		"only the hours of the day b ran in": {span(before-enough, three*enough-half, steady(mem100)), join(span(after+half, half,
			steady(mem120)), span(base+half, half, steady(mem120)), span(base+enough+half, half, steady(mem120))),
			alignedDay, enough, tierBefore},
		"no shared hour of the day": {span(before, enough, steady(mem100)), join(span(base, half, steady(mem120)),
			span(base+enough, half, steady(mem120))),
			"none", enough, tierBefore},
		"a rollout's shared hour is left out": {span(before, enough+one, steady(mem100)), span(after, enough+one,
			steady(mem120)), alignedDay, enough, tierBefore},
		"a day together is compared side by side": {span(before, two*enough, steady(mem100)), span(after, two*enough,
			steady(mem120)), "hours", enough, tierTogether},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.seed(t, webSeries(one), tc.a)
			e.seed(t, webSeries(two), tc.b)
			data := e.compare(t, versions())
			if data.Tier != tc.tier || data.Aligned != tc.aligned || data.Sides.A.Hours != tc.hoursA {
				t.Errorf("tier %d, aligned %q, %d hours of a, want tier %d, %q, %d", data.Tier, data.Aligned, data.Sides.A.Hours,
					tc.tier, tc.aligned, tc.hoursA)
			}
		})
	}
}

func TestCompareSideBySideStartsAtMedium(t *testing.T) {
	e := newEnv(t)
	e.seed(t, webSeries(one), span(after, enough, steady(mem100)))
	e.seed(t, webSeries(two), span(after, enough, steady(mem120)))
	got := verdict(t, e.compare(t, versions()), memory)
	if got.Outcome != higher || got.Confidence != medium || !slices.Equal(got.Reasons, []string{"side_by_side"}) {
		t.Errorf("verdict = %+v, want higher at medium confidence for side_by_side", got)
	}
}

func TestCompareDescribesEachSide(t *testing.T) {
	e := newEnv(t)
	peak := changed(mem140, func(b *bucket) { b.MemP95, b.MemMax, b.Restarts, b.OOMKills = mem160, limit256, two, one })
	e.seed(t, webSeries(one), join(span(before, enough, steady(mem100)), span(before, one, peak)))
	e.seed(t, webSeries(two), span(after, enough, steady(mem120)))
	e.mr.HSet(imagedata.UsageDailyKey(webSeries(one)), strconv.Itoa(before/enough), steady(mem100).Encode())
	e.mr.HSet(metaKey, metaLast, strconv.Itoa(startHour), "metrics", yes, metaCapped, yes)
	data := e.compare(t, versions())
	side := data.Sides.A
	want := imageusage.Side{
		Workloads: one, Hours: enough, PodDays: one, Pods: one, Restarts: two, OOMKills: one, RestartsPerPodDay: two,
		OOMKillsPerPodDay: one,
		From:              before * hourSec, To: after * hourSec,
		CPU: imageusage.Metric{Median: cpu100, P95: cpu100, Max: cpu100, Request: cpu100, Limit: cpu100},
		Memory: imageusage.Metric{Median: mem100 * bytesPerKiB, P95: mem100 * bytesPerKiB, Max: limit256 * bytesPerKiB,
			Request: mem100 * bytesPerKiB, Limit: limit256 * bytesPerKiB},
	}
	hourlyPoints, dailyPoints := side.Hourly, side.Daily
	// The trend and the right-sizing have tests of their own.
	side.Hourly, side.Daily, side.MemoryTrend, side.RightSizing = nil, nil, imageusage.MemoryTrend{}, nil
	if fmt.Sprint(side) != fmt.Sprint(want) {
		t.Errorf("side a = %+v, want %+v", side, want)
	}
	first := imageusage.Point{At: before * hourSec, CPU: cpu100, CPUP95: cpu100, Memory: mem140 * bytesPerKiB,
		MemoryP95: mem160 * bytesPerKiB, Pods: one}
	if len(hourlyPoints) != enough || hourlyPoints[none] != first || len(dailyPoints) != one || dailyPoints[none].At != before/enough*daySec {
		t.Errorf("hourly = %+v, daily = %+v", hourlyPoints, dailyPoints)
	}
	if data.SampledAt != startHour || !data.MetricsAvailable || !data.Capped || !data.Enabled || *data.Workload != (imageusage.Candidate{
		Namespace: nsShop, Kind: deployment, Name: web, Container: appName,
	}) {
		t.Errorf("data = %+v", data)
	}
}

func TestCompareAcrossWorkloadsShowsDataWithoutAVerdict(t *testing.T) {
	e := newEnv(t)
	e.seed(t, webSeries(one), span(after, enough, steady(mem100)))
	e.seed(t, series(one, nsPay, web), span(after, enough+one, steady(mem140)))
	e.seed(t, series(one, "kube-system", web), span(after, enough, steady(mem160)))
	e.seed(t, series(two, nsShop, api), span(after, enough, steady(mem120)))
	e.excluded = []string{"kube-system"}
	data := e.compare(t, versions())
	if data.Tier != tierCross || data.Workload != nil || len(data.Candidates) != none || data.Sides.A.Workloads != two || data.Sides.A.Pods != two ||
		data.Sides.A.Memory.Median != mem120*bytesPerKiB || data.Sides.A.Hours != enough+one {
		t.Errorf("data = %+v, want tier 3 with a's two workloads pooled per replica", data)
	}
	unjudged(t, data.Verdicts)
}

func unjudged(t *testing.T, verdicts []imageusage.Verdict) {
	t.Helper()
	for _, v := range verdicts {
		if v.Outcome != noVerdict || v.Confidence != noVerdict || !slices.Equal(v.Reasons, []string{"cross_workload"}) {
			t.Errorf("verdict = %+v, want none for cross_workload", v)
		}
	}
	if len(verdicts) != three {
		t.Errorf("%d verdicts, want memory, CPU and restarts", len(verdicts))
	}
}

func TestCompareChoosesTheWorkload(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{web, api} {
		e.seed(t, series(one, nsShop, name), span(before, enough, steady(mem100)))
		e.seed(t, series(two, nsShop, name), span(after, enough, steady(mem120)))
	}
	e.seed(t, "garbled", span(after, one, steady(mem100)))
	data := e.compare(t, versions())
	if len(data.Candidates) != two || data.Workload.Name != api || data.Sides.A.Workloads != one {
		t.Errorf("candidates = %+v, workload = %+v, want both and the first by name", data.Candidates, data.Workload)
	}
	chosen := versions()
	chosen.Workload = webRef
	if data = e.compare(t, chosen); data.Workload.Name != web {
		t.Errorf("workload = %+v, want the one asked for", data.Workload)
	}
	chosen.Repository, chosen.Workload = nginx, "shop/deployment/other/app"
	if _, err := e.sampler().Compare(t.Context(), chosen); !errors.Is(err, imageusage.ErrNoPair) {
		t.Errorf("err = %v, want ErrNoPair for a workload that does not run both", err)
	}
}

func TestCompareReadsOneVersionAlone(t *testing.T) {
	e := newEnv(t)
	e.seed(t, webSeries(one), span(after, enough, steady(mem100)))
	e.seed(t, series(one, nsShop, api), span(after, enough, steady(mem120)))
	e.seed(t, series(two, nsShop, "other"), span(after, enough, steady(mem160)))
	alone := imageusage.Query{A: digest(one)}
	data := e.compare(t, alone)
	if len(data.Candidates) != two || data.Workload.Name != api || data.Tier != none || len(data.Verdicts) != none ||
		data.Sides.A.Workloads != one || data.Sides.A.Hours != enough || data.Sides.A.Memory.Median != mem120*bytesPerKiB ||
		data.Sides.B.Workloads != none || data.Sides.B.Hourly == nil {
		t.Errorf("data = %+v, want a's two workloads as candidates, the first read alone, and no verdict", data)
	}
	alone.Repository, alone.Workload = nginx, "shop/deployment/other/app"
	if _, err := e.sampler().Compare(t.Context(), alone); !errors.Is(err, imageusage.ErrNoPair) {
		t.Errorf("err = %v, want ErrNoPair for a workload that does not run the version", err)
	}
}

func TestCompareOpensOnTheBusiestWorkload(t *testing.T) {
	e := newEnv(t)
	busy := changed(mem120, func(b *bucket) { b.Pods = three })
	for _, name := range []string{web, api} {
		e.seed(t, series(one, nsShop, name), span(before, enough, steady(mem100)))
	}
	e.seed(t, series(two, nsShop, api), span(after, enough, steady(mem120)))
	e.seed(t, series(two, nsShop, web), span(after, enough, busy))
	if data := e.compare(t, versions()); data.Workload.Name != web {
		t.Errorf("workload = %+v, want web, with the most pods over both versions", data.Workload)
	}
	if data := e.compare(t, imageusage.Query{A: digest(two)}); data.Workload.Name != web {
		t.Errorf("workload = %+v, want web, with the most pods of the version", data.Workload)
	}
	e.failOn(hgetall, imagedata.UsageHourlyKeyPrefix)
	if _, err := e.sampler().Compare(t.Context(), imageusage.Query{Repository: nginx, A: digest(two)}); !errors.Is(err, errInjected) {
		t.Errorf("err = %v, want the injected failure from reading the candidates' hours", err)
	}
}

func TestCompareWithoutData(t *testing.T) {
	e := newEnv(t)
	for i := range enough {
		e.seed(t, series(one, nsShop, fmt.Sprintf("w%02d", i)), span(after, one, steady(mem100)))
	}
	data := e.compare(t, versions())
	if data.Tier != none || len(data.Verdicts) != none || data.Sides.A.Workloads != pooled ||
		data.Sides.B.Hours != none || data.Sides.B.Hourly == nil {
		t.Errorf("data = %+v, want no tier, no verdict and at most 20 pooled series", data)
	}
	e.interval = none
	if data = e.compare(t, versions()); data.Enabled || data.Sides.A.Workloads != none {
		t.Errorf("data = %+v, want only enabled=false with the sampler off", data)
	}
}

func TestCompareFailsClosed(t *testing.T) {
	tests := map[string]func(e *env){
		"excluded namespaces": func(e *env) { e.excludedErr = errInjected },
		"the repository set":  func(e *env) { e.failOn("smembers", imagedata.UsageRepositoryKeyPrefix) },
		"the meta":            func(e *env) { e.failOn(hgetall, imagedata.UsageMetaKey) },
		"the hours":           func(e *env) { e.failOn(hgetall, imagedata.UsageHourlyKeyPrefix) },
	}
	for name, arrange := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.seed(t, webSeries(one), span(before, one, steady(mem100)))
			arrange(e)
			q := versions()
			q.Repository = nginx
			if _, err := e.sampler().Compare(t.Context(), q); !errors.Is(err, errInjected) {
				t.Errorf("err = %v, want the injected failure", err)
			}
		})
	}
}

func TestQueryValid(t *testing.T) {
	long := string(make([]byte, tooLong))
	tests := map[string]struct {
		q    imageusage.Query
		want bool
	}{
		"two digests":         {versions(), true},
		"the same digest":     {imageusage.Query{A: digest(one), B: digest(one)}, false},
		"one version alone":   {imageusage.Query{A: digest(one)}, true},
		"no a":                {imageusage.Query{B: digest(two)}, false},
		"b with a separator":  {imageusage.Query{A: digest(one), B: digest(two) + "|x"}, false},
		"a separator":         {imageusage.Query{A: digest(one) + "|x", B: digest(two)}, false},
		"a digest too long":   {imageusage.Query{A: long, B: digest(two)}, false},
		"a workload too long": {imageusage.Query{A: digest(one), B: digest(two), Workload: long}, false},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tc.q.Valid(); got != tc.want {
				t.Errorf("Valid() = %t, want %t", got, tc.want)
			}
		})
	}
}
