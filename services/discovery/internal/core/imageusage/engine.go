package imageusage

import (
	"cmp"
	"math"
	"slices"

	"github.com/telark/telark/services/discovery/internal/constants"
)

var confidenceNames = map[int]string{
	constants.UsageLevelNone: constants.UsageConfidenceNone, constants.UsageLevelLow: constants.UsageConfidenceLow,
	constants.UsageLevelMedium: constants.UsageConfidenceMedium, constants.UsageLevelHigh: constants.UsageConfidenceHigh,
}

func pick(buckets map[int64]Bucket, keep func(int64) bool) []point {
	out := make([]point, constants.DefaultInitValue, len(buckets))
	for at, b := range buckets {
		if keep(at) {
			out = append(out, point{at: at, bucket: b})
		}
	}
	slices.SortFunc(out, func(x, y point) int { return cmp.Compare(x.at, y.at) })
	return out
}

func everything(int64) bool { return true }

// window picks hours both versions ran in, side by side under the same traffic, when there are enough; otherwise each version's own hours without
// the rollout's shared ones, on the same hours of the week or of the day when both still have enough of those.
func window(a, b map[int64]Bucket) (tier int, aligned string, wa, wb []point) {
	shared := func(at int64) bool {
		_, both := b[at]
		_, ok := a[at]
		return ok && both
	}
	own := func(at int64) bool { return !shared(at) }
	if wa = pick(a, shared); len(wa) >= constants.UsageMinBuckets {
		return constants.UsageTierSideBySide, constants.UsageAlignedHours, wa, pick(b, shared)
	}
	for _, cycle := range []struct {
		name  string
		hours int64
	}{{constants.UsageAlignedWeek, constants.HoursPerWeek}, {constants.UsageAlignedDay, constants.HoursPerDay}} {
		wa, wb = slotted(a, b, own, cycle.hours), slotted(b, a, own, cycle.hours)
		if min(len(wa), len(wb)) >= constants.UsageMinBuckets {
			return constants.UsageTierBeforeAfter, cycle.name, wa, wb
		}
	}
	return constants.UsageTierBeforeAfter, constants.UsageAlignedNone, pick(a, own), pick(b, own)
}

func slotted(of, other map[int64]Bucket, own func(int64) bool, cycle int64) []point {
	slots := map[int64]bool{}
	for at := range other {
		if own(at) {
			slots[at%cycle] = true
		}
	}
	return pick(of, func(at int64) bool { return own(at) && slots[at%cycle] })
}

func values(points []point, read func(*Bucket) float64) []float64 {
	out := make([]float64, constants.DefaultInitValue, len(points))
	for i := range points {
		if points[i].bucket.Samples > constants.DefaultInitValue {
			out = append(out, read(&points[i].bucket))
		}
	}
	return out
}

func median(vals []float64) float64 {
	if len(vals) == constants.DefaultInitValue {
		return constants.DefaultInitValue
	}
	sorted := slices.Sorted(slices.Values(vals))
	mid := len(sorted) / constants.UsageHalf
	if len(sorted)%constants.UsageHalf == constants.DefaultAddValue {
		return sorted[mid]
	}
	return (sorted[mid-constants.DefaultAddValue] + sorted[mid]) / constants.UsageHalf
}

func round(v float64) float64 {
	return math.Round(v*constants.UsageRoundFactor) / constants.UsageRoundFactor
}

// spread is the pooled median absolute deviation: how far each version's own hours sit from its median.
func spread(a []float64, ma float64, b []float64, mb float64) float64 {
	deviations := make([]float64, constants.DefaultInitValue, len(a)+len(b))
	for _, v := range a {
		deviations = append(deviations, math.Abs(v-ma))
	}
	for _, v := range b {
		deviations = append(deviations, math.Abs(v-mb))
	}
	return median(deviations)
}

func distinct(a, b []point, read func(*Bucket) uint64) bool {
	seen := map[uint64]bool{}
	for _, points := range [][]point{a, b} {
		for i := range points {
			seen[read(&points[i].bucket)] = true
		}
	}
	return len(seen) > constants.DefaultAddValue
}

func pods(b *Bucket) float64 { return float64(b.Pods) }

// confidence starts from what the tier allows and loses one level for each thing, besides the version, that
// also changed between the two windows.
func confidence(tier int, a, b []point) (level int, reasons []string) {
	level, reasons = constants.UsageLevelHigh, []string{}
	lower := func(reason string, applies bool) {
		if applies {
			level, reasons = level-constants.DefaultAddValue, append(reasons, reason)
		}
	}
	lower(constants.UsageReasonSideBySide, tier == constants.UsageTierSideBySide)
	lower(constants.UsageReasonResources, distinct(a, b, func(b *Bucket) uint64 { return b.CPURequest }) ||
		distinct(a, b, func(b *Bucket) uint64 { return b.CPULimit }) || distinct(a, b, func(b *Bucket) uint64 { return b.MemRequest }) ||
		distinct(a, b, func(b *Bucket) uint64 { return b.MemLimit }))
	before, after := median(values(a, pods)), median(values(b, pods))
	lower(constants.UsageReasonReplicas, math.Abs(after-before) > constants.UsageReplicaChange*before)
	lower(constants.UsageReasonConfig, distinct(a, b, func(b *Bucket) uint64 { return b.Config }))
	lower(constants.UsageReasonHPA, autoscaled(a, b))
	return level, reasons
}

func autoscaled(a, b []point) bool {
	scaled := func(p point) bool { return p.bucket.Flags&constants.UsageFlagHPA != constants.DefaultInitValue }
	return slices.ContainsFunc(a, scaled) || slices.ContainsFunc(b, scaled)
}

func named(level int) string {
	return confidenceNames[max(level, constants.UsageLevelLow)]
}

// judge answers memory, CPU and restarts, in that order. A difference counts only when it is at least the
// minimum change and wider than twice the spread inside the versions.
func judge(tier int, a, b []point) []Verdict {
	if tier == constants.UsageTierCross {
		return []Verdict{unjudged(constants.UsageMetricMemory), unjudged(constants.UsageMetricCPU), unjudged(constants.UsageMetricRestarts)}
	}
	level, reasons := confidence(tier, a, b)
	memory, memoryReasons := level, reasons
	// A runtime such as the JVM sizes itself from the limit, so another limit explains a memory change by itself.
	if distinct(a, b, func(b *Bucket) uint64 { return b.MemLimit }) {
		memory, memoryReasons = level-constants.DefaultAddValue, append(slices.Clone(reasons), constants.UsageReasonMemoryLimit)
	}
	cpu := func(b *Bucket) float64 { return float64(b.CPUAvg) }
	if autoscaled(a, b) {
		// Under an autoscaler the per-replica CPU follows its target, so the workload's total is compared.
		cpu = func(b *Bucket) float64 { return float64(b.CPUAvg * b.Pods) }
	}
	return []Verdict{
		measured(constants.UsageMetricMemory, values(a, func(b *Bucket) float64 { return float64(b.MemAvg * constants.UsageBytesPerKiB) }),
			values(b, func(b *Bucket) float64 { return float64(b.MemAvg * constants.UsageBytesPerKiB) }), named(memory), memoryReasons),
		// CPU follows load, and there is no traffic signal to tell load from the version.
		measured(constants.UsageMetricCPU, values(a, cpu), values(b, cpu), named(min(level, constants.UsageLevelMedium)),
			append(slices.Clone(reasons), constants.UsageReasonNoTraffic)),
		restarted(a, b, named(level), reasons),
	}
}

func unjudged(metric string) Verdict {
	return Verdict{Metric: metric, Outcome: constants.UsageOutcomeNone, Confidence: constants.UsageConfidenceNone,
		Reasons: []string{constants.UsageReasonCross}}
}

func insufficient(metric string) Verdict {
	return Verdict{Metric: metric, Outcome: constants.UsageOutcomeInsufficient, Confidence: constants.UsageConfidenceNone,
		Reasons: []string{constants.UsageReasonNotEnough}}
}

func measured(metric string, a, b []float64, confidence string, reasons []string) Verdict {
	if min(len(a), len(b)) < constants.UsageMinBuckets {
		return insufficient(metric)
	}
	ma, mb := median(a), median(b)
	v := Verdict{Metric: metric, Outcome: constants.UsageOutcomeSame, Confidence: confidence, A: round(ma), B: round(mb), Reasons: reasons}
	if ma <= constants.DefaultInitValue {
		return v
	}
	v.ChangePercent = round((mb - ma) / ma * constants.UsagePercent)
	if math.Abs(v.ChangePercent) < constants.UsageMinChangePct || math.Abs(mb-ma) <= constants.UsageSpreadFactor*spread(a, ma, b, mb) {
		return v
	}
	v.Outcome = constants.UsageOutcomeLower
	if mb > ma {
		v.Outcome = constants.UsageOutcomeHigher
	}
	return v
}

func total(points []point, read func(*Bucket) uint64) uint64 {
	var sum uint64
	for i := range points {
		sum += read(&points[i].bucket)
	}
	return sum
}

func podDays(points []point) float64 {
	return float64(total(points, func(b *Bucket) uint64 { return b.PodSeconds })) / constants.SecondsPerDay
}

func rate(events uint64, days float64) float64 {
	if days <= constants.DefaultInitValue {
		return constants.DefaultInitValue
	}
	return float64(events) / days
}

// rose holds for enough events at more than the ratio of the other side's rate; a rate of zero counts as any rise.
func rose(events uint64, to, from float64) bool {
	return events >= constants.UsageMinEvents && to > constants.UsageEventRatio*from
}

// restarted compares restarts per pod-day; OOM kills are judged the same way and named when they are what rose.
func restarted(a, b []point, confidence string, reasons []string) Verdict {
	if min(len(a), len(b)) < constants.UsageMinBuckets {
		return insufficient(constants.UsageMetricRestarts)
	}
	restarts := func(b *Bucket) uint64 { return b.Restarts }
	kills := func(b *Bucket) uint64 { return b.OOMKills }
	daysA, daysB := podDays(a), podDays(b)
	ra, rb := rate(total(a, restarts), daysA), rate(total(b, restarts), daysB)
	ka, kb := rate(total(a, kills), daysA), rate(total(b, kills), daysB)
	v := Verdict{Metric: constants.UsageMetricRestarts, Outcome: constants.UsageOutcomeSame, Confidence: confidence, A: round(ra), B: round(rb),
		Reasons: reasons}
	switch {
	case rose(total(b, kills), kb, ka):
		v.Outcome, v.Reasons = constants.UsageOutcomeHigher, append(slices.Clone(reasons), constants.UsageReasonOOM)
	case rose(total(b, restarts), rb, ra):
		v.Outcome = constants.UsageOutcomeHigher
	case rose(total(a, restarts), ra, rb):
		v.Outcome = constants.UsageOutcomeLower
	default:
		// Neither side rose: the outcome stays the same.
	}
	return v
}
