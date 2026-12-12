package imageusage

import (
	"encoding/base64"
	"encoding/binary"
	"math"
	"slices"

	"github.com/telark/telark/services/discovery/internal/constants"
)

func (b *Bucket) fields() []*uint64 {
	return []*uint64{
		&b.PodSeconds, &b.Samples, &b.Pods, &b.CPUAvg, &b.CPUP95, &b.CPUMax, &b.MemAvg, &b.MemP95, &b.MemMax,
		&b.Restarts, &b.OOMKills, &b.CPURequest, &b.CPULimit, &b.MemRequest, &b.MemLimit, &b.Config, &b.Flags,
	}
}

// Encode packs the fields as varints in base64: text the analyzer's client can read, and short enough (under 64
// bytes) for Valkey to keep a series' hash as one listpack.
func (b Bucket) Encode() string {
	return encode(b.fields())
}

// DecodeBucket reads the fields a value holds, in order: one written before a field was added reads as zero there.
func DecodeBucket(text string) (Bucket, bool) {
	var b Bucket
	return b, decode(text, b.fields())
}

func (x *Extra) fields() []*uint64 {
	return []*uint64{
		&x.Samples, &x.Present, &x.PageCache, &x.Ephemeral, &x.Volumes, &x.RxBytes, &x.TxBytes, &x.RxPackets, &x.TxPackets,
		&x.NetErrors, &x.NetDrops, &x.ReadOps, &x.WriteOps, &x.Throttle, &x.Starts, &x.StartP50, &x.StartP95, &x.ReadyP50,
		&x.ReadyP95, &x.Pulls, &x.PullP50, &x.ImageBytes, &x.ProbeFailures,
	}
}

func (x Extra) Encode() string {
	return encode(x.fields())
}

func DecodeExtra(text string) (Extra, bool) {
	var x Extra
	return x, decode(text, x.fields())
}

func encode(fields []*uint64) string {
	var raw []byte
	for _, field := range fields {
		raw = binary.AppendUvarint(raw, *field)
	}
	return base64.RawStdEncoding.EncodeToString(raw)
}

func decode(text string, fields []*uint64) bool {
	raw, err := base64.RawStdEncoding.DecodeString(text)
	if err != nil || len(raw) == constants.DefaultInitValue {
		return false
	}
	for _, field := range fields {
		value, size := binary.Uvarint(raw)
		if size <= constants.DefaultInitValue {
			return len(raw) == constants.DefaultInitValue
		}
		*field, raw = value, raw[size:]
	}
	return true
}

// merge adds a later part to an earlier one: averages weigh by samples, the peaks keep the highest, and the
// requests, limits and marks are the later part's.
func merge(earlier, later Bucket) Bucket {
	out := later
	out.PodSeconds += earlier.PodSeconds
	out.Samples += earlier.Samples
	out.Pods = max(earlier.Pods, later.Pods)
	out.Restarts += earlier.Restarts
	out.OOMKills += earlier.OOMKills
	out.CPUP95, out.CPUMax = max(earlier.CPUP95, later.CPUP95), max(earlier.CPUMax, later.CPUMax)
	out.MemP95, out.MemMax = max(earlier.MemP95, later.MemP95), max(earlier.MemMax, later.MemMax)
	if out.Samples > constants.DefaultInitValue {
		out.CPUAvg = (earlier.CPUAvg*earlier.Samples + later.CPUAvg*later.Samples) / out.Samples
		out.MemAvg = (earlier.MemAvg*earlier.Samples + later.MemAvg*later.Samples) / out.Samples
	}
	return out
}

func summarize(values []uint32) (avg, p95, peak uint64) {
	if len(values) == constants.DefaultInitValue {
		return avg, p95, peak
	}
	sorted := slices.Sorted(slices.Values(values))
	var sum uint64
	for _, v := range sorted {
		sum += uint64(v)
	}
	return sum / uint64(len(sorted)), uint64(percentile(sorted, constants.UsagePercentile)), uint64(sorted[len(sorted)-constants.DefaultAddValue])
}

// percentile is the nearest-rank one of a sorted, non-empty slice.
func percentile[T any](sorted []T, p float64) T {
	rank := int(math.Ceil(p*float64(len(sorted)))) - constants.DefaultAddValue
	return sorted[max(rank, constants.DefaultInitValue)]
}

func (a *accumulator) bucket() Bucket {
	b := a.info.baseline
	b.PodSeconds, b.Samples, b.Pods, b.Restarts, b.OOMKills = a.podSeconds, uint64(len(a.cpu)), a.pods, a.restarts, a.oomKills
	b.CPUAvg, b.CPUP95, b.CPUMax = summarize(a.cpu)
	b.MemAvg, b.MemP95, b.MemMax = summarize(a.mem)
	if a.carried != nil {
		return merge(*a.carried, b)
	}
	return b
}

func (a *accumulator) extraBucket() Extra {
	x := a.extra.bucket()
	if a.carriedX != nil {
		return mergeExtra(*a.carriedX, x)
	}
	return x
}

// mergeExtra weighs the readings' averages by their samples and the timings by their counts; the p95s keep the
// highest, the counts add up and the image size is the later one's.
func mergeExtra(earlier, later Extra) Extra {
	out := later
	out.Samples += earlier.Samples
	out.Present |= earlier.Present
	weigh := func(a, b, wa, wb uint64) uint64 {
		if wa+wb == constants.DefaultInitValue {
			return max(a, b)
		}
		return (a*wa + b*wb) / (wa + wb)
	}
	for i, field := range out.averaged() {
		*field = weigh(*earlier.averaged()[i], *later.averaged()[i], earlier.Samples, later.Samples)
	}
	out.StartP50 = weigh(earlier.StartP50, later.StartP50, earlier.Starts, later.Starts)
	out.ReadyP50 = weigh(earlier.ReadyP50, later.ReadyP50, earlier.Starts, later.Starts)
	out.StartP95, out.ReadyP95 = max(earlier.StartP95, later.StartP95), max(earlier.ReadyP95, later.ReadyP95)
	out.PullP50 = weigh(earlier.PullP50, later.PullP50, earlier.Pulls, later.Pulls)
	out.Starts += earlier.Starts
	out.Pulls += earlier.Pulls
	out.ProbeFailures += earlier.ProbeFailures
	if out.ImageBytes == constants.DefaultInitValue {
		out.ImageBytes = earlier.ImageBytes
	}
	return out
}

func (x *Extra) averaged() []*uint64 {
	return []*uint64{
		&x.PageCache, &x.Ephemeral, &x.Volumes, &x.RxBytes, &x.TxBytes, &x.RxPackets, &x.TxPackets, &x.NetErrors, &x.NetDrops,
		&x.ReadOps, &x.WriteOps, &x.Throttle,
	}
}
