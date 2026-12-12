package imageusage

import (
	"math"
	"slices"

	"github.com/telark/telark/services/discovery/internal/constants"
)

// enrich adds what the kubelets and the pods' events tell about a side's hours.
func enrich(side *Side, points []point) {
	side.Network = network(points)
	side.Storage = storage(points)
	side.MemoryTrend = memoryTrend(points)
	side.Startup, side.Pulls = startup(points), pulls(points)
	side.Probes.Failures = sumExtra(points, func(x *Extra) uint64 { return x.ProbeFailures })
	side.Probes.PerPodHour = round(rate(side.Probes.Failures, podDays(points)*constants.HoursPerDay))
	side.Stalled = slices.ContainsFunc(points, func(p point) bool { return flagged(p.bucket, constants.UsageFlagStalled) })
	throttle := extraValues(points, constants.UsagePresentCFS, func(x *Extra) uint64 { return x.Throttle })
	if len(throttle) > constants.DefaultInitValue {
		side.Throttling = Throttling{Reported: true, Ratio: round(median(throttle) / constants.UsageBasisPoints)}
	}
	side.RightSizing = rightSizing(side)
}

// extraValues reads one field of the hours whose readings hold every kind present names.
func extraValues(points []point, present uint64, read func(*Extra) uint64) []float64 {
	out := []float64{}
	for i := range points {
		x := &points[i].extra
		if x.Samples > constants.DefaultInitValue && x.Present&present == present {
			out = append(out, float64(read(x)))
		}
	}
	return out
}

func sumExtra(points []point, read func(*Extra) uint64) uint64 {
	var sum uint64
	for i := range points {
		sum += read(&points[i].extra)
	}
	return sum
}

func perSecond(points []point, read func(*Extra) uint64) float64 {
	return round(median(extraValues(points, constants.UsagePresentNet, read)) / constants.SecondsPerHour)
}

func network(points []point) Network {
	out := Network{HostNetwork: slices.ContainsFunc(points, func(p point) bool { return flagged(p.bucket, constants.UsageFlagHostNetwork) })}
	if len(extraValues(points, constants.UsagePresentNet, func(x *Extra) uint64 { return x.RxBytes })) == constants.DefaultInitValue {
		return out
	}
	out.Reported = true
	out.RxBytes = perSecond(points, func(x *Extra) uint64 { return x.RxBytes })
	out.TxBytes = perSecond(points, func(x *Extra) uint64 { return x.TxBytes })
	out.RxPackets = perSecond(points, func(x *Extra) uint64 { return x.RxPackets })
	out.TxPackets = perSecond(points, func(x *Extra) uint64 { return x.TxPackets })
	out.Errors = perSecond(points, func(x *Extra) uint64 { return x.NetErrors })
	out.Drops = perSecond(points, func(x *Extra) uint64 { return x.NetDrops })
	if out.TxBytes > constants.DefaultInitValue {
		out.Ratio = round(out.RxBytes / out.TxBytes)
	}
	return out
}

func storage(points []point) Storage {
	ephemeral := extraValues(points, constants.UsagePresentStorage, func(x *Extra) uint64 { return x.Ephemeral })
	out := Storage{Reported: len(ephemeral) > constants.DefaultInitValue}
	if out.Reported {
		out.Ephemeral = uint64(median(ephemeral)) * constants.UsageBytesPerKiB
		out.Volumes = uint64(median(extraValues(points, constants.UsagePresentStorage, func(x *Extra) uint64 { return x.Volumes }))) *
			constants.UsageBytesPerKiB
		out.EphemeralGrowth = round(slopeMiB(points, constants.UsagePresentStorage, func(p *point) uint64 { return p.extra.Ephemeral }))
	}
	reads := extraValues(points, constants.UsagePresentIO, func(x *Extra) uint64 { return x.ReadOps })
	if out.IOReported = len(reads) > constants.DefaultInitValue; out.IOReported {
		out.ReadIOPS = round(median(reads) / constants.SecondsPerHour)
		writes := extraValues(points, constants.UsagePresentIO, func(x *Extra) uint64 { return x.WriteOps })
		out.WriteIOPS = round(median(writes) / constants.SecondsPerHour)
	}
	return out
}

// slopeMiB is the least-squares slope, in MiB per hour, of a KiB field over the hours that hold it.
func slopeMiB(points []point, present uint64, read func(*point) uint64) float64 {
	slope, _, _ := fit(points, present, read)
	return slope
}

// fit draws the least-squares line through a KiB field per hour: its slope in MiB per hour, its value at the first
// hour, and the share of the spread it explains.
func fit(points []point, present uint64, read func(*point) uint64) (slope, start, explained float64) {
	var xs, ys []float64
	for i := range points {
		p := &points[i]
		if usable(p, present) {
			xs, ys = append(xs, float64(p.at)), append(ys, float64(read(p))/constants.UsageBytesPerKiB)
		}
	}
	if len(xs) < constants.UsageHalf {
		return slope, start, explained
	}
	mx, my := mean(xs), mean(ys)
	var sxy, sxx, syy float64
	for i := range xs {
		sxy += (xs[i] - mx) * (ys[i] - my)
		sxx += (xs[i] - mx) * (xs[i] - mx)
		syy += (ys[i] - my) * (ys[i] - my)
	}
	if sxx == constants.DefaultInitValue || syy == constants.DefaultInitValue {
		return slope, my, explained
	}
	slope = sxy / sxx
	return slope, my - slope*(mx-xs[constants.DefaultInitValue]), sxy * sxy / (sxx * syy)
}

// usable holds for an hour with readings: CPU and memory ones when present is zero, the kubelet's of every kind
// present names otherwise.
func usable(p *point, present uint64) bool {
	if present == constants.DefaultInitValue {
		return p.bucket.Samples > constants.DefaultInitValue
	}
	return p.extra.Samples > constants.DefaultInitValue && p.extra.Present&present == present
}

func mean(values []float64) float64 {
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

// memoryTrend flags a likely leak: a steady rise of the working set over at least a day that adds a tenth or more.
func memoryTrend(points []point) MemoryTrend {
	slope, start, explained := fit(points, constants.DefaultInitValue, func(p *point) uint64 { return p.bucket.MemAvg })
	hours := len(values(points, func(b *Bucket) float64 { return float64(b.MemAvg) }))
	out := MemoryTrend{Slope: round(slope)}
	out.LikelyLeak = hours >= constants.UsageMinBuckets && slope > constants.DefaultInitValue && explained >= constants.UsageLeakFit &&
		slope*float64(hours) >= constants.UsageLeakGrowth*start
	cache := extraValues(points, constants.UsagePresentCache, func(x *Extra) uint64 { return x.PageCache })
	if len(cache) > constants.DefaultInitValue {
		out.PageCache = uint64(median(cache)) * constants.UsageBytesPerKiB
	}
	return out
}

func seconds(ms float64) float64 {
	return round(ms / constants.UsageMillisPerSecond)
}

// timings reads the hourly p50s and p95s of the hours that hold a count: the median of the p50s, the p95 of the p95s.
func timings(points []point, count, p50, p95 func(*Extra) uint64) (mid, high float64) {
	var mids, highs []float64
	for i := range points {
		if x := &points[i].extra; count(x) > constants.DefaultInitValue {
			mids, highs = append(mids, float64(p50(x))), append(highs, float64(p95(x)))
		}
	}
	if len(mids) == constants.DefaultInitValue {
		return mid, high
	}
	return seconds(median(mids)), seconds(percentile(slices.Sorted(slices.Values(highs)), constants.UsagePercentile))
}

func startup(points []point) Startup {
	starts := func(x *Extra) uint64 { return x.Starts }
	out := Startup{Count: sumExtra(points, starts)}
	out.StartedP50, out.StartedP95 = timings(points, starts, func(x *Extra) uint64 { return x.StartP50 }, func(x *Extra) uint64 { return x.StartP95 })
	out.ReadyP50, out.ReadyP95 = timings(points, starts, func(x *Extra) uint64 { return x.ReadyP50 }, func(x *Extra) uint64 { return x.ReadyP95 })
	return out
}

func pulls(points []point) Pulls {
	count := func(x *Extra) uint64 { return x.Pulls }
	out := Pulls{Count: sumExtra(points, count)}
	out.P50, _ = timings(points, count, func(x *Extra) uint64 { return x.PullP50 }, func(x *Extra) uint64 { return x.PullP50 })
	for i := range points {
		out.ImageBytes = max(out.ImageBytes, points[i].extra.ImageBytes)
	}
	return out
}

func stepUp(value, step float64) uint64 {
	return uint64(math.Ceil(value/step) * step)
}

// rightSizing suggests requests from the p95 plus headroom and limits with more of it, and what all replicas would
// free at the current requests. It needs a day of hours.
func rightSizing(side *Side) *RightSizing {
	if side.Hours < constants.UsageMinBuckets {
		return nil
	}
	out := &RightSizing{
		CPURequest:    max(stepUp(side.CPU.P95*constants.UsageRequestHeadroom, constants.UsageCPUStep), constants.UsageCPUStep),
		CPULimit:      max(stepUp(side.CPU.P95*constants.UsageLimitHeadroom, constants.UsageCPUStep), constants.UsageCPUStep),
		MemoryRequest: stepUp(side.Memory.P95*constants.UsageRequestHeadroom, constants.UsageBytesPerMiB),
		MemoryLimit: stepUp(max(side.Memory.P95*constants.UsageLimitHeadroom, float64(side.Memory.Max)*constants.UsagePeakHeadroom),
			constants.UsageBytesPerMiB),
	}
	if side.CPU.Request > out.CPURequest {
		out.IdleCores = round(float64(side.CPU.Request-out.CPURequest) * side.Pods / constants.UsageMilliPerCore)
	}
	if side.Memory.Request > out.MemoryRequest {
		out.IdleGiB = round(float64(side.Memory.Request-out.MemoryRequest) * side.Pods / constants.UsageBytesPerGiB)
	}
	return out
}
