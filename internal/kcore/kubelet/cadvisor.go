package kubelet

import (
	"bufio"
	"bytes"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/telark/telark/internal/kcore/constants"
)

// The network series in the order of netSeries; each is per pod and interface.
var networkIndex = map[string]int{
	constants.MetricNetRxBytes: constants.KubeletNetRxBytes, constants.MetricNetTxBytes: constants.KubeletNetTxBytes,
	constants.MetricNetRxPackets: constants.KubeletNetRxPackets, constants.MetricNetTxPackets: constants.KubeletNetTxPackets,
	constants.MetricNetRxErrors: constants.KubeletNetRxErrors, constants.MetricNetTxErrors: constants.KubeletNetTxErrors,
	constants.MetricNetRxDropped: constants.KubeletNetRxDropped, constants.MetricNetTxDropped: constants.KubeletNetTxDropped,
}

var containerSeries = map[string]bool{
	constants.MetricCFSPeriods: true, constants.MetricCFSThrottled: true, constants.MetricFSReads: true,
	constants.MetricFSWrites: true, constants.MetricMemoryCache: true,
}

var keptLabels = []string{
	constants.KubeletLabelNamespace, constants.KubeletLabelPod, constants.KubeletLabelContainer, constants.KubeletLabelInterface,
}

// scan reads the text exposition format line by line: a line past the length cap fails the read, and a line
// that does not parse is skipped.
func scan(body io.Reader, keep func(sample)) error {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, constants.KubeletLineBuffer), constants.KubeletMaxLineBytes)
	for scanner.Scan() {
		if s, ok := parseLine(scanner.Bytes()); ok {
			keep(s)
		}
	}
	return scanner.Err()
}

func parseLine(line []byte) (sample, bool) {
	end := bytes.IndexAny(line, constants.KubeletNameEnd)
	if end <= constants.ZeroValue || line[constants.ZeroValue] == constants.KubeletComment {
		return sample{}, false
	}
	name := string(line[:end])
	if _, net := networkIndex[name]; !net && !containerSeries[name] {
		return sample{}, false
	}
	rest, labels := line[end:], map[string]string{}
	if rest[constants.ZeroValue] == constants.KubeletLabelsOpen {
		var ok bool
		if labels, rest, ok = parseLabels(rest[constants.SingleItem:]); !ok {
			return sample{}, false
		}
	}
	fields := strings.Fields(string(rest))
	if len(fields) == constants.EmptySliceLength {
		return sample{}, false
	}
	value, err := strconv.ParseFloat(fields[constants.ZeroValue], constants.KubeletFloatBits)
	if err != nil || math.IsNaN(value) || math.IsInf(value, constants.ZeroValue) || value < constants.ZeroValue {
		return sample{}, false
	}
	return sample{name: name, labels: labels, value: value}, true
}

func parseLabels(rest []byte) (map[string]string, []byte, bool) {
	labels := map[string]string{}
	for {
		rest = bytes.TrimLeft(rest, constants.KubeletSpace)
		if len(rest) == constants.EmptySliceLength {
			return nil, nil, false
		}
		if rest[constants.ZeroValue] == constants.KubeletLabelsClose {
			return labels, rest[constants.SingleItem:], true
		}
		eq := bytes.IndexByte(rest, constants.KubeletLabelAssign)
		if eq <= constants.ZeroValue || eq+constants.SingleItem >= len(rest) || rest[eq+constants.SingleItem] != constants.KubeletLabelQuote {
			return nil, nil, false
		}
		key := string(bytes.TrimSpace(rest[:eq]))
		value, after, ok := unquote(rest[eq+constants.SingleItem+constants.SingleItem:])
		if !ok {
			return nil, nil, false
		}
		for _, kept := range keptLabels {
			if key == kept {
				labels[key] = value
			}
		}
		rest = bytes.TrimPrefix(after, []byte{constants.KubeletLabelSeparator})
	}
}

func unquote(rest []byte) (string, []byte, bool) {
	var out []byte
	for i := constants.ZeroValue; i < len(rest); i++ {
		switch c := rest[i]; {
		case c == constants.KubeletLabelQuote:
			return string(out), rest[i+constants.SingleItem:], true
		case c == constants.KubeletLabelEscape && i+constants.SingleItem < len(rest):
			i++
			if rest[i] == constants.KubeletEscapedNewline {
				out = append(out, constants.KubeletNewline)
			} else {
				out = append(out, rest[i])
			}
		default:
			out = append(out, c)
		}
	}
	return constants.EmptyString, nil, false
}

// add keeps, per interface, the highest value any row of the pod reports: a runtime may repeat the pod's network
// series on each of its containers.
func (c Counters) add(ref PodRef, s sample) {
	pod := c[ref]
	if pod == nil {
		pod = &PodCounters{Containers: map[string]*ContainerCounters{}, interfaces: map[string]*netSeries{}}
		c[ref] = pod
	}
	if i, ok := networkIndex[s.name]; ok {
		iface := s.labels[constants.KubeletLabelInterface]
		if pod.interfaces[iface] == nil {
			pod.interfaces[iface] = &netSeries{}
		}
		pod.interfaces[iface][i] = max(pod.interfaces[iface][i], s.value)
		return
	}
	name := s.labels[constants.KubeletLabelContainer]
	if name == constants.EmptyString && (s.name == constants.MetricFSReads || s.name == constants.MetricFSWrites) {
		if pod.IO == nil {
			pod.IO = &ContainerCounters{}
		}
		pod.IO.add(s)
	}
	if name == constants.EmptyString || name == constants.KubeletPauseContainer {
		return
	}
	cc := pod.Containers[name]
	if cc == nil {
		cc = &ContainerCounters{}
		pod.Containers[name] = cc
	}
	cc.add(s)
}

func (c *ContainerCounters) add(s sample) {
	switch s.name {
	case constants.MetricCFSPeriods:
		c.CFSPeriods, c.CFS = s.value, true
	case constants.MetricCFSThrottled:
		c.CFSThrottled = s.value
	case constants.MetricFSReads:
		// One row per device.
		c.Reads, c.IO = c.Reads+s.value, true
	case constants.MetricFSWrites:
		c.Writes, c.IO = c.Writes+s.value, true
	default:
		c.PageCache, c.Cache = s.value, true
	}
}

func (p *PodCounters) sumInterfaces() {
	if len(p.interfaces) == constants.EmptySliceLength {
		return
	}
	var sum netSeries
	for _, series := range p.interfaces {
		for i := range sum {
			sum[i] += series[i]
		}
	}
	p.Network = &NetworkCounters{
		RxBytes: sum[constants.KubeletNetRxBytes], TxBytes: sum[constants.KubeletNetTxBytes],
		RxPackets: sum[constants.KubeletNetRxPackets], TxPackets: sum[constants.KubeletNetTxPackets],
		Errors: sum[constants.KubeletNetRxErrors] + sum[constants.KubeletNetTxErrors],
		Drops:  sum[constants.KubeletNetRxDropped] + sum[constants.KubeletNetTxDropped],
	}
}

// Since gives the rates per second from an earlier reading of the same pod; false when a counter went down.
func (n *NetworkCounters) Since(earlier *NetworkCounters, seconds float64) (NetworkCounters, bool) {
	if n.RxBytes < earlier.RxBytes || n.TxBytes < earlier.TxBytes || n.RxPackets < earlier.RxPackets ||
		n.TxPackets < earlier.TxPackets || n.Errors < earlier.Errors || n.Drops < earlier.Drops {
		return NetworkCounters{}, false
	}
	return NetworkCounters{
		RxBytes: (n.RxBytes - earlier.RxBytes) / seconds, TxBytes: (n.TxBytes - earlier.TxBytes) / seconds,
		RxPackets: (n.RxPackets - earlier.RxPackets) / seconds, TxPackets: (n.TxPackets - earlier.TxPackets) / seconds,
		Errors: (n.Errors - earlier.Errors) / seconds, Drops: (n.Drops - earlier.Drops) / seconds,
	}, true
}

// Since gives IO operations per second and the CFS periods of the interval; false when a counter went down, as
// it does when the container starts again.
func (c *ContainerCounters) Since(earlier *ContainerCounters, seconds float64) (ContainerRates, bool) {
	if c.Reads < earlier.Reads || c.Writes < earlier.Writes || c.CFSPeriods < earlier.CFSPeriods ||
		c.CFSThrottled < earlier.CFSThrottled {
		return ContainerRates{}, false
	}
	return ContainerRates{
		Reads: (c.Reads - earlier.Reads) / seconds, Writes: (c.Writes - earlier.Writes) / seconds, IO: c.IO && earlier.IO,
		Throttled: c.CFSThrottled - earlier.CFSThrottled, Periods: c.CFSPeriods - earlier.CFSPeriods,
	}, true
}
