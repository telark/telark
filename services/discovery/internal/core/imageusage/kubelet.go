package imageusage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/telark/telark/internal/kcore/kubelet"
	"github.com/telark/telark/services/discovery/internal/constants"
	"golang.org/x/sync/errgroup"
	"k8s.io/apimachinery/pkg/types"
)

// readKubelets asks the kubelet of every node that runs an indexed pod, a few nodes at a time, within half the
// interval. A node that fails is left out of this tick; it reports whether every node answered.
func (s *Sampler) readKubelets(ctx context.Context, now time.Time) (map[types.NamespacedName]*nodeReading, bool) {
	if s.settings.Kubelet == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, s.settings.Interval/constants.UsageKubeletShare)
	defer cancel()
	hosts := map[string]bool{}
	for _, info := range s.pods {
		if info.host != constants.EmptyString {
			hosts[info.host] = true
		}
	}
	results := make(map[string]nodeResult, len(hosts))
	var mu sync.Mutex
	group := errgroup.Group{}
	group.SetLimit(constants.UsageKubeletParallel)
	keep := func(ref kubelet.PodRef) bool {
		_, ok := s.pods[types.NamespacedName{Namespace: ref.Namespace, Name: ref.Name}]
		return ok
	}
	for host := range hosts {
		group.Go(func() error {
			storage, errStorage := s.settings.Kubelet.Storage(ctx, host)
			var counters kubelet.Counters
			var errCounters error
			var unreached *url.Error
			// A node the first read could not reach would hold the second one as long.
			if !errors.As(errStorage, &unreached) {
				counters, errCounters = s.settings.Kubelet.Counters(ctx, host, keep)
			}
			mu.Lock()
			defer mu.Unlock()
			results[host] = nodeResult{storage: storage, counters: counters, err: cmp.Or(errStorage, errCounters)}
			return nil
		})
	}
	// Each node's error stays in its result.
	_ = group.Wait()
	return s.collect(results, now)
}

func (s *Sampler) collect(results map[string]nodeResult, now time.Time) (map[types.NamespacedName]*nodeReading, bool) {
	var failed int
	var first error
	for _, host := range slices.Sorted(maps.Keys(results)) {
		if err := results[host].err; err != nil {
			failed, first = failed+constants.DefaultAddValue, cmp.Or(first, err)
		}
	}
	if failed > constants.DefaultInitValue && !s.deaf {
		s.settings.Logger.Warn(fmt.Sprintf(string(constants.WarnImagesUsageKubelet), failed, len(results), first))
	}
	s.deaf = failed > constants.DefaultInitValue
	out := make(map[types.NamespacedName]*nodeReading, len(s.pods))
	previous := make(map[types.NamespacedName]*counted, len(s.pods))
	for key, info := range s.pods {
		result := results[info.host]
		ref := kubelet.PodRef{Namespace: key.Namespace, Name: key.Name}
		reading := &nodeReading{containers: map[string]kubelet.ContainerRates{}}
		if stored, ok := result.storage[ref]; ok {
			reading.storage = &stored
		}
		if counters := result.counters[ref]; counters != nil {
			reading.counters = counters
			since(reading, s.previous[key], info, now)
			previous[key] = &counted{uid: info.uid, at: now, counters: counters}
		}
		out[key] = reading
	}
	s.previous = previous
	return out, len(results) > constants.DefaultInitValue && failed == constants.DefaultInitValue
}

// since turns two readings of the same pod into rates per second. A counter that went down belongs to a container
// that started again: that container has no rate this tick.
func since(reading *nodeReading, last *counted, info *podInfo, now time.Time) {
	if last == nil || last.uid != info.uid || !now.After(last.at) {
		return
	}
	seconds := now.Sub(last.at).Seconds()
	if current, earlier := reading.counters.Network, last.counters.Network; current != nil && earlier != nil && !info.hostNetwork {
		if network, ok := current.Since(earlier, seconds); ok {
			reading.network = &network
		}
	}
	for name, current := range reading.counters.Containers {
		if earlier := last.counters.Containers[name]; earlier != nil {
			if rates, ok := current.Since(earlier, seconds); ok {
				reading.containers[name] = rates
			}
		}
	}
	podIO(reading, last, info.only, seconds)
}

// podIO reads a container's IO from its pod's row where the runtime has none per container (Docker). The row covers
// every container, so a pod that runs more than one gets no IO.
func podIO(reading *nodeReading, last *counted, only string, seconds float64) {
	current, earlier := reading.counters.IO, last.counters.IO
	if only == constants.EmptyString || current == nil || earlier == nil {
		return
	}
	if c := reading.counters.Containers[only]; c != nil && c.IO {
		return
	}
	if pod, ok := current.Since(earlier, seconds); ok {
		rates := reading.containers[only]
		rates.Reads, rates.Writes, rates.IO = pod.Reads, pod.Writes, pod.IO
		reading.containers[only] = rates
	}
}

// addReading adds one warm container's kubelet reading to its series' hour.
func (x *extraAccumulator) addReading(reading *nodeReading, name string) {
	if reading == nil {
		return
	}
	if reading.storage != nil {
		x.storage++
		x.ephemeral += float64(reading.storage.Containers[name]) / constants.UsageBytesPerKiB
		x.volumes += float64(reading.storage.Volumes) / constants.UsageBytesPerKiB
	}
	if c := reading.counters; c != nil && c.Containers[name] != nil && c.Containers[name].Cache {
		x.cache++
		x.pageCache += c.Containers[name].PageCache / constants.UsageBytesPerKiB
	}
	if n := reading.network; n != nil {
		x.net++
		x.network.RxBytes, x.network.TxBytes = x.network.RxBytes+n.RxBytes, x.network.TxBytes+n.TxBytes
		x.network.RxPackets, x.network.TxPackets = x.network.RxPackets+n.RxPackets, x.network.TxPackets+n.TxPackets
		x.network.Errors, x.network.Drops = x.network.Errors+n.Errors, x.network.Drops+n.Drops
	}
	r, ok := reading.containers[name]
	if !ok {
		return
	}
	if r.IO {
		x.io++
		x.reads, x.writes = x.reads+r.Reads, x.writes+r.Writes
	}
	x.throttled, x.periods = x.throttled+r.Throttled, x.periods+r.Periods
}

func perHour(sum float64, readings uint64) uint64 {
	return uint64(sum / float64(readings) * constants.SecondsPerHour)
}

func average(sum float64, readings uint64) uint64 {
	if readings == constants.DefaultInitValue {
		return constants.DefaultInitValue
	}
	return uint64(sum / float64(readings))
}

func timing(values []uint32) (p50, p95 uint64) {
	if len(values) == constants.DefaultInitValue {
		return p50, p95
	}
	sorted := slices.Sorted(slices.Values(values))
	return uint64(percentile(sorted, constants.UsageMedian)), uint64(percentile(sorted, constants.UsagePercentile))
}

func (x *extraAccumulator) bucket() Extra {
	out := Extra{
		Samples: max(x.storage, x.cache, x.net, x.io), PageCache: average(x.pageCache, x.cache),
		Ephemeral: average(x.ephemeral, x.storage), Volumes: average(x.volumes, x.storage),
		Starts: uint64(len(x.starts)), Pulls: uint64(len(x.pulls)), ImageBytes: x.image, ProbeFailures: x.probes,
	}
	if x.storage > constants.DefaultInitValue {
		out.Present |= constants.UsagePresentStorage
	}
	if x.cache > constants.DefaultInitValue {
		out.Present |= constants.UsagePresentCache
	}
	if x.net > constants.DefaultInitValue {
		out.Present |= constants.UsagePresentNet
		out.RxBytes, out.TxBytes = perHour(x.network.RxBytes, x.net), perHour(x.network.TxBytes, x.net)
		out.RxPackets, out.TxPackets = perHour(x.network.RxPackets, x.net), perHour(x.network.TxPackets, x.net)
		out.NetErrors, out.NetDrops = perHour(x.network.Errors, x.net), perHour(x.network.Drops, x.net)
	}
	if x.io > constants.DefaultInitValue {
		out.Present |= constants.UsagePresentIO
		out.ReadOps, out.WriteOps = perHour(x.reads, x.io), perHour(x.writes, x.io)
	}
	if x.periods > constants.DefaultInitValue {
		out.Present |= constants.UsagePresentCFS
		out.Throttle = uint64(x.throttled / x.periods * constants.UsageBasisPoints)
	}
	out.StartP50, out.StartP95 = timing(x.starts)
	out.ReadyP50, out.ReadyP95 = timing(x.ready)
	out.PullP50, _ = timing(x.pulls)
	return out
}

// appendTiming keeps at most UsageMaxTimings values per hour: a crash-looping workload would grow it each index.
func appendTiming(values []uint32, value time.Duration) []uint32 {
	ms := value.Milliseconds()
	if len(values) >= constants.UsageMaxTimings || ms < constants.DefaultInitValue {
		return values
	}
	return append(values, clamp(uint64(ms)))
}
