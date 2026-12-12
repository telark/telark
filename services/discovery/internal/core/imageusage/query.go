package imageusage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/constants"
)

var ErrNoPair = errors.New(string(constants.ErrImagesUsageNoPair))

func (q Query) Valid() bool {
	digest := func(d string) bool {
		return d != constants.EmptyString && len(d) <= constants.ImagesRepositoryMax && !strings.Contains(d, imagedata.SeriesSeparator)
	}
	return digest(q.A) && (q.single() || digest(q.B) && q.A != q.B) && len(q.Workload) <= constants.ImagesRepositoryMax
}

func (q Query) single() bool {
	return q.B == constants.EmptyString
}

func (c Candidate) ref() string {
	return strings.Join([]string{c.Namespace, c.Kind, c.Name, c.Container}, constants.PathSeparator)
}

func candidate(s series) Candidate {
	return Candidate{Namespace: s.workload.namespace, Kind: s.workload.kind, Name: s.workload.name, Container: s.container}
}

// Compare fails closed like the inventory. Two versions one workload ran get verdicts; versions only different workloads ran are shown as data.
// Without B it reads A alone: its workloads are the candidates, B stays empty and the tier none.
func (s *Sampler) Compare(ctx context.Context, q Query) (*CompareData, error) {
	data := &CompareData{
		Repository: q.Repository, A: q.A, B: q.B, Enabled: s.settings.Interval > constants.DefaultInitValue,
		Aligned: constants.UsageAlignedNone, Candidates: []Candidate{}, Verdicts: []Verdict{},
	}
	if !data.Enabled {
		return data, nil
	}
	excluded, err := s.settings.Excluded(ctx)
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesUsageRead), err)
	}
	var meta usageMeta
	ids, err := s.settings.Redis.SMembers(ctx, imagedata.UsageRepositoryKey(q.Repository)).Result()
	if err = cmp.Or(err, s.settings.Redis.HGetAll(ctx, imagedata.UsageMetaKey).Scan(&meta)); err != nil {
		return nil, fmt.Errorf(string(constants.ErrImagesUsageRead), err)
	}
	data.SampledAt, data.MetricsAvailable, data.KubeletAvailable, data.Capped = meta.LastSampleAt, meta.Metrics, meta.Kubelet, meta.Capped
	a, b := ran(ids, q.A, excluded), ran(ids, q.B, excluded)
	data.Candidates = candidatesOf(a, b, q.single())
	ref := q.Workload
	if ref == constants.EmptyString {
		if ref, err = s.busiest(ctx, data.Candidates, a, b); err != nil {
			return nil, err
		}
	}
	if chosen, ok := choose(data.Candidates, ref); ok {
		data.Workload = &chosen
		keep := func(s series) bool { return candidate(s) != chosen }
		a, b = slices.DeleteFunc(a, keep), slices.DeleteFunc(b, keep)
	} else if q.Workload != constants.EmptyString {
		return nil, ErrNoPair
	}
	return data, s.fill(ctx, data, a, b)
}

func ran(ids []string, digest string, excluded []string) []series {
	out := []series{}
	for _, id := range slices.Sorted(slices.Values(ids)) {
		parsed, ok := parseSeries(id)
		if ok && parsed.digest == digest && !slices.Contains(excluded, parsed.workload.namespace) && len(out) < constants.UsageMaxPooled {
			out = append(out, parsed)
		}
	}
	return out
}

func candidatesOf(a, b []series, single bool) []Candidate {
	out := []Candidate{}
	for _, s := range a {
		c := candidate(s)
		if single || slices.ContainsFunc(b, func(other series) bool { return candidate(other) == c }) {
			out = append(out, c)
		}
	}
	return out
}

// busiest is the candidate that ran the most pods, each version's median of its hourly replicas (as Side.Pods)
// summed over both versions; a tie keeps the first. It reads each candidate's hours once.
func (s *Sampler) busiest(ctx context.Context, candidates []Candidate, a, b []series) (string, error) {
	switch len(candidates) {
	case constants.DefaultInitValue:
		return constants.EmptyString, nil
	case constants.DefaultAddValue:
		return candidates[constants.DefaultInitValue].ref(), nil
	}
	shared := slices.DeleteFunc(slices.Concat(a, b), func(x series) bool { return !slices.Contains(candidates, candidate(x)) })
	hourly, err := fetch(ctx, s.settings.Redis, ids(shared), imagedata.UsageHourlyKey, nil)
	if err != nil {
		return constants.EmptyString, err
	}
	weight := map[Candidate]float64{}
	for i, x := range shared {
		weight[candidate(x)] += median(values(pick(decodeAll(hourly[i]), everything), pods))
	}
	best := candidates[constants.DefaultInitValue]
	for _, c := range candidates[constants.DefaultAddValue:] {
		if weight[c] > weight[best] {
			best = c
		}
	}
	return best.ref(), nil
}

func choose(candidates []Candidate, ref string) (Candidate, bool) {
	i := slices.IndexFunc(candidates, func(c Candidate) bool { return c.ref() == ref })
	if i < constants.DefaultInitValue {
		return Candidate{}, false
	}
	return candidates[i], true
}

func (s series) id() string {
	return imagedata.SeriesID(s.repository, s.digest, s.workload.namespace, s.workload.kind, s.workload.name, s.container)
}

// fetch reads one hash of each series, whole or only the given fields.
func fetch(ctx context.Context, rdb *goredis.Client, ids []string, key func(string) string, fields []string) ([]map[string]string, error) {
	whole, picked := make([]*goredis.MapStringStringCmd, len(ids)), make([]*goredis.SliceCmd, len(ids))
	err := pipeline(ctx, rdb, len(ids), func(pipe goredis.Pipeliner, i int) {
		if fields == nil {
			whole[i] = pipe.HGetAll(ctx, key(ids[i]))
			return
		}
		picked[i] = pipe.HMGet(ctx, key(ids[i]), fields...)
	})
	// A failed batch leaves the later ones unsent.
	if err != nil {
		return nil, err
	}
	out := make([]map[string]string, len(ids))
	for i := range ids {
		if fields == nil {
			out[i] = whole[i].Val()
			continue
		}
		out[i] = map[string]string{}
		for j, value := range picked[i].Val() {
			if text, ok := value.(string); ok {
				out[i][fields[j]] = text
			}
		}
	}
	return out, nil
}

// pool merges the series of one side per hour or day: each replica weighs the same, whatever workload runs it.
func pool(hashes []map[string]string) map[int64]Bucket {
	out := map[int64]Bucket{}
	for _, fields := range hashes {
		for at, b := range decodeAll(fields) {
			if earlier, ok := out[at]; ok {
				replicas := earlier.Pods + b.Pods
				b = merge(earlier, b)
				b.Pods = replicas
			}
			out[at] = b
		}
	}
	return out
}

func poolExtras(hashes []map[string]string) map[int64]Extra {
	out := map[int64]Extra{}
	for _, fields := range hashes {
		for name, raw := range fields {
			at, err := strconv.ParseInt(name, constants.IntBase10, constants.IntBitSize64)
			if x, ok := DecodeExtra(raw); ok && err == nil {
				if earlier, seen := out[at]; seen {
					x = mergeExtra(earlier, x)
				}
				out[at] = x
			}
		}
	}
	return out
}

func ids(side []series) []string {
	out := make([]string, len(side))
	for i := range side {
		out[i] = side[i].id()
	}
	return out
}

// history reads a side's hours with what the kubelets added to them, and its days.
func (s *Sampler) history(ctx context.Context, side []series, fields []string) (hours map[int64]Bucket, extras map[int64]Extra,
	days map[int64]Bucket, err error,
) {
	list := ids(side)
	hourly, errH := fetch(ctx, s.settings.Redis, list, imagedata.UsageHourlyKey, fields)
	extra, errX := fetch(ctx, s.settings.Redis, list, imagedata.UsageExtraKey, fields)
	hours, extras = pool(hourly), poolExtras(extra)
	if fields != nil {
		return hours, extras, nil, cmp.Or(errH, errX)
	}
	daily, errD := fetch(ctx, s.settings.Redis, list, imagedata.UsageDailyKey, nil)
	return hours, extras, pool(daily), cmp.Or(errH, errX, errD)
}

func attach(points []point, extras map[int64]Extra) []point {
	for i := range points {
		points[i].extra = extras[points[i].at]
	}
	return points
}

func (s *Sampler) fill(ctx context.Context, data *CompareData, a, b []series) error {
	hourlyA, extraA, dailyA, errA := s.history(ctx, a, nil)
	hourlyB, extraB, dailyB, errB := s.history(ctx, b, nil)
	if err := cmp.Or(errA, errB); err != nil {
		return err
	}
	wa, wb := pick(hourlyA, everything), pick(hourlyB, everything)
	switch {
	case min(len(wa), len(wb)) == constants.DefaultInitValue:
		data.Tier = constants.UsageTierNone
	case data.Workload == nil:
		data.Tier = constants.UsageTierCross
	default:
		data.Tier, data.Aligned, wa, wb = window(hourlyA, hourlyB)
		data.Rollout = rollout(hourlyA, hourlyB)
	}
	if data.Tier != constants.UsageTierNone {
		data.Verdicts = judge(data.Tier, wa, wb)
	}
	data.Sides = Sides{A: summarizeSide(attach(wa, extraA), len(a)), B: summarizeSide(attach(wb, extraB), len(b))}
	data.Sides.A.Hourly, data.Sides.A.Daily = chart(hourlyA, constants.SecondsPerHour), chart(dailyA, constants.SecondsPerDay)
	data.Sides.B.Hourly, data.Sides.B.Daily = chart(hourlyB, constants.SecondsPerHour), chart(dailyB, constants.SecondsPerDay)
	health, err := s.settings.Redis.HMGet(ctx, imagedata.UsageHealthKey,
		imagedata.RegistryField(data.Repository, data.A), imagedata.RegistryField(data.Repository, data.B)).Result()
	if err != nil {
		return fmt.Errorf(string(constants.ErrImagesUsageRead), err)
	}
	data.Sides.A.Health = imagedata.DecodeHealth(health[constants.DefaultInitValue])
	data.Sides.B.Health = imagedata.DecodeHealth(health[constants.DefaultAddValue])
	return nil
}

// rollout reads the hours of one workload: those both versions ran in, and each return to A alone after an hour
// that ran B.
func rollout(a, b map[int64]Bucket) *Rollout {
	out := &Rollout{}
	hours := slices.Sorted(maps.Keys(a))
	hours = slices.Compact(slices.Sorted(slices.Values(append(hours, slices.Collect(maps.Keys(b))...))))
	var afterB bool
	for _, at := range hours {
		_, inA := a[at]
		bucket, inB := b[at]
		if inA && inB {
			out.Hours++
		}
		if inA && !inB && afterB {
			out.Rollbacks++
		}
		afterB = inB
		out.Stalled = out.Stalled || flagged(a[at], constants.UsageFlagStalled) || flagged(bucket, constants.UsageFlagStalled)
	}
	return out
}

func flagged(b Bucket, flag uint64) bool {
	return b.Flags&flag != constants.DefaultInitValue
}

func chart(buckets map[int64]Bucket, seconds int64) []Point {
	points := pick(buckets, everything)
	out := make([]Point, len(points))
	for i, p := range points {
		out[i] = Point{
			At: p.at * seconds, CPU: p.bucket.CPUAvg, CPUP95: p.bucket.CPUP95, Pods: p.bucket.Pods,
			Memory: p.bucket.MemAvg * constants.UsageBytesPerKiB, MemoryP95: p.bucket.MemP95 * constants.UsageBytesPerKiB,
		}
	}
	return out
}

func summarizeSide(points []point, workloads int) Side {
	side := Side{Workloads: workloads, Hours: len(points), Hourly: []Point{}, Daily: []Point{}}
	if len(points) == constants.DefaultInitValue {
		return side
	}
	last := points[len(points)-constants.DefaultAddValue]
	side.From, side.To = points[constants.DefaultInitValue].at*constants.SecondsPerHour, (last.at+constants.DefaultAddValue)*constants.SecondsPerHour
	side.PodDays, side.Pods = round(podDays(points)), median(values(points, pods))
	side.Restarts = total(points, func(b *Bucket) uint64 { return b.Restarts })
	side.OOMKills = total(points, func(b *Bucket) uint64 { return b.OOMKills })
	side.RestartsPerPodDay, side.OOMKillsPerPodDay = round(rate(side.Restarts, podDays(points))), round(rate(side.OOMKills, podDays(points)))
	side.CPU = metric(points, constants.DefaultAddValue, last.bucket.CPURequest, last.bucket.CPULimit,
		func(b *Bucket) stats { return stats{avg: b.CPUAvg, p95: b.CPUP95, peak: b.CPUMax} })
	side.Memory = metric(points, constants.UsageBytesPerKiB, last.bucket.MemRequest, last.bucket.MemLimit,
		func(b *Bucket) stats { return stats{avg: b.MemAvg, p95: b.MemP95, peak: b.MemMax} })
	enrich(&side, points)
	return side
}

// metric is the side's median of the hourly averages, the p95 of the hourly p95s and the highest peak.
func metric(points []point, unit, request, limit uint64, read func(*Bucket) stats) Metric {
	m := Metric{Request: request * unit, Limit: limit * unit}
	m.Median = round(median(values(points, func(b *Bucket) float64 { return float64(read(b).avg * unit) })))
	p95s := slices.Sorted(slices.Values(values(points, func(b *Bucket) float64 { return float64(read(b).p95 * unit) })))
	if len(p95s) > constants.DefaultInitValue {
		m.P95 = percentile(p95s, constants.UsagePercentile)
	}
	for i := range points {
		m.Max = max(m.Max, read(&points[i].bucket).peak*unit)
	}
	return m
}
