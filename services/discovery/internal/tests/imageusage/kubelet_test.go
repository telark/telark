package imageusage_test

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/kcore/kubelet"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

const (
	nodeA         = "10.0.0.1"
	nodeB         = "10.0.0.2"
	presentAll    = 31
	presentLocal  = 28
	presentStored = 24
	presentIO     = 2
	hostNetwork   = 4
	tenPercent    = 1000
	kubeletDown   = "kubelet readings of 1 of 2 nodes"
	metaKubelet   = "kubelet"
)

type fakeKubelet struct {
	mu        sync.Mutex
	storage   map[string]kubelet.Storage
	counters  map[string]kubelet.Counters
	failing   map[string]error
	kept      []kubelet.PodRef
	deadlines []time.Duration
	counted   []string
}

func (f *fakeKubelet) Storage(ctx context.Context, host string) (kubelet.Storage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if deadline, ok := ctx.Deadline(); ok {
		f.deadlines = append(f.deadlines, time.Until(deadline))
	}
	return f.storage[host], f.failing[host]
}

func (f *fakeKubelet) Counters(_ context.Context, host string, keep func(kubelet.PodRef) bool) (kubelet.Counters, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.counted = append(f.counted, host)
	out := kubelet.Counters{}
	for ref, counters := range f.counters[host] {
		if keep(ref) {
			f.kept = append(f.kept, ref)
			out[ref] = counters
		}
	}
	return out, f.failing[host]
}

// set gives a pod on node A's next reading: its counters after the given seconds at the fixture's rates.
func (f *fakeKubelet) set(pod *corev1.Pod, seconds float64, io bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	ref := kubelet.PodRef{Namespace: pod.Namespace, Name: pod.Name}
	if f.storage[nodeA] == nil {
		f.storage[nodeA], f.counters[nodeA] = kubelet.Storage{}, kubelet.Counters{}
	}
	f.storage[nodeA][ref] = kubelet.PodStorage{Containers: map[string]uint64{appName: ephemeralBytes}, Volumes: volumeBytes}
	c := &kubelet.PodCounters{Containers: map[string]*kubelet.ContainerCounters{appName: {
		CFSPeriods: periodsPerSecond * seconds, CFSThrottled: throttledPerSecond * seconds, CFS: true,
		Reads: readsPerSecond * seconds, Writes: writesPerSecond * seconds, IO: io, PageCache: cacheBytes, Cache: true,
	}}}
	c.Network = &kubelet.NetworkCounters{
		RxBytes: rxPerSecond * seconds, TxBytes: txPerSecond * seconds, RxPackets: packetsPerSecond * seconds,
		TxPackets: packetsPerSecond * seconds, Errors: errorsPerSecond * seconds,
	}
	f.counters[nodeA][ref] = c
}

const (
	ephemeralBytes     = 2 << 20
	volumeBytes        = 1 << 20
	cacheBytes         = 4 << 20
	periodsPerSecond   = 10.0
	throttledPerSecond = 1.0
	readsPerSecond     = 2.0
	writesPerSecond    = 1.0
	podReadsPerSecond  = 5.0
	podWritesPerSecond = 3.0
	sideName           = "side"
	rxPerSecond        = 100.0
	txPerSecond        = 50.0
	packetsPerSecond   = 10.0
	errorsPerSecond    = 1.0
	minuteSec          = 60
	sixMinSec          = 360
)

var podsResource = corev1.SchemeGroupVersion.WithResource(pods)

func newFake() *fakeKubelet {
	return &fakeKubelet{storage: map[string]kubelet.Storage{}, counters: map[string]kubelet.Counters{}, failing: map[string]error{}}
}

func onNode(pod *corev1.Pod, host string, uid types.UID) *corev1.Pod {
	pod.Status.HostIP, pod.UID = host, uid
	return pod
}

func (e *env) extraHour(t *testing.T, id string) (imageusage.Extra, bool) {
	t.Helper()
	raw, ok := e.mr.HGet(imagedata.UsageExtraKey(id), strconv.Itoa(base)), e.mr.Exists(imagedata.UsageExtraKey(id))
	if !ok {
		return imageusage.Extra{}, false
	}
	x, decoded := imageusage.DecodeExtra(raw)
	if !decoded {
		t.Fatalf("extra %q does not decode", raw)
	}
	return x, true
}

func TestKubeletReadingsFillTheExtraHour(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	e := newEnv(t, pod)
	e.readings = []metricsv1beta1.PodMetrics{reading(pod, cpuLow, "100Mi")}
	fake := newFake()
	e.kubelet = fake
	s := e.sampler()
	fake.set(pod, none, true)
	s.Sample(t.Context(), at(base, none))
	fake.set(pod, minuteSec, true)
	s.Sample(t.Context(), at(base, one))
	fake.set(pod, sixMinSec, true)
	s.Sample(t.Context(), at(base, sixMin))
	got, ok := e.extraHour(t, webSeries(one))
	want := imageusage.Extra{
		Samples: three, Present: presentAll, PageCache: cacheBytes / bytesPerKiB,
		Ephemeral: ephemeralBytes / bytesPerKiB, Volumes: volumeBytes / bytesPerKiB,
		RxBytes: rxPerSecond * hourSec, TxBytes: txPerSecond * hourSec, RxPackets: packetsPerSecond * hourSec,
		TxPackets: packetsPerSecond * hourSec, NetErrors: errorsPerSecond * hourSec, ReadOps: readsPerSecond * hourSec,
		WriteOps: writesPerSecond * hourSec, Throttle: tenPercent,
	}
	if !ok || got != want {
		t.Errorf("extra = %+v, want %+v", got, want)
	}
	if meta := e.mr.HGet(metaKey, metaKubelet); meta != yes {
		t.Errorf("meta kubelet = %q, want every node read", meta)
	}
}

func TestHostNetworkAndMissingIOAreLeftOut(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	pod.Spec.HostNetwork = true
	e := newEnv(t, pod)
	fake := newFake()
	e.kubelet = fake
	s := e.sampler()
	fake.set(pod, none, false)
	s.Sample(t.Context(), at(base, none))
	fake.set(pod, minuteSec, false)
	s.Sample(t.Context(), at(base, sixMin))
	got, _ := e.extraHour(t, webSeries(one))
	if got.Present != presentLocal || got.RxBytes != none || got.ReadOps != none {
		t.Errorf("extra = %+v, want no network and no IO", got)
	}
	if b := e.baseHour(t, webSeries(one)); b.Flags&hostNetwork == none {
		t.Errorf("flags = %d, want the hostNetwork mark", b.Flags)
	}
}

// setPodIO gives a pod's own IO row next to what set gave its containers; bare drops those, as Docker does.
func (f *fakeKubelet) setPodIO(pod *corev1.Pod, seconds float64, bare bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.counters[nodeA][kubelet.PodRef{Namespace: pod.Namespace, Name: pod.Name}]
	c.IO = &kubelet.ContainerCounters{Reads: podReadsPerSecond * seconds, Writes: podWritesPerSecond * seconds, IO: true}
	if bare {
		c.Containers = map[string]*kubelet.ContainerCounters{}
	}
}

// podIOHour samples a pod twice, its counters at from and then at to seconds, and reads the hour stored.
func podIOHour(t *testing.T, pod *corev1.Pod, containerIO, bare bool, from, to float64) (imageusage.Extra, bool) {
	t.Helper()
	e := newEnv(t, pod)
	fake := newFake()
	e.kubelet = fake
	s := e.sampler()
	fake.set(pod, from, containerIO)
	fake.setPodIO(pod, from, bare)
	s.Sample(t.Context(), at(base, none))
	fake.set(pod, to, containerIO)
	fake.setPodIO(pod, to, bare)
	s.Sample(t.Context(), at(base, sixMin))
	return e.extraHour(t, webSeries(one))
}

func TestPodIOCountsOnlyForASingleContainer(t *testing.T) {
	always := corev1.ContainerRestartPolicyAlways
	podReads, podWrites := uint64(podReadsPerSecond*hourSec), uint64(podWritesPerSecond*hourSec)
	cases := map[string]struct {
		change        func(*corev1.PodSpec)
		containerIO   bool
		bare          bool
		from, to      float64
		reads, writes uint64
		throttle      uint64
	}{
		"no container rows": {bare: true, to: sixMinSec, reads: podReads, writes: podWrites},
		"container rows without IO keep their throttling": {
			to: sixMinSec, reads: podReads, writes: podWrites, throttle: tenPercent,
		},
		"container IO wins": {
			containerIO: true, to: sixMinSec, reads: readsPerSecond * hourSec, writes: writesPerSecond * hourSec, throttle: tenPercent,
		},
		"a finished init container": {
			change: func(s *corev1.PodSpec) { s.InitContainers = []corev1.Container{{Name: sideName}} },
			bare:   true, to: sixMinSec, reads: podReads, writes: podWrites,
		},
		"a second container": {
			change: func(s *corev1.PodSpec) { s.Containers = append(s.Containers, corev1.Container{Name: sideName}) },
			bare:   true, to: sixMinSec,
		},
		"a native sidecar": {
			change: func(s *corev1.PodSpec) {
				s.InitContainers = []corev1.Container{{Name: sideName, RestartPolicy: &always}}
			},
			bare: true, to: sixMinSec,
		},
		"a debug container": {
			change: func(s *corev1.PodSpec) { s.EphemeralContainers = make([]corev1.EphemeralContainer, one) },
			bare:   true, to: sixMinSec,
		},
		"a counter that went down": {bare: true, from: sixMinSec, to: minuteSec},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
			if tc.change != nil {
				tc.change(&pod.Spec)
			}
			got, ok := podIOHour(t, pod, tc.containerIO, tc.bare, tc.from, tc.to)
			if !ok || (got.Present&presentIO != none) != (tc.reads != none) {
				t.Fatalf("extra = %+v, stored %v, want IO present only with reads %d", got, ok, tc.reads)
			}
			if got.ReadOps != tc.reads || got.WriteOps != tc.writes || got.Throttle != tc.throttle {
				t.Errorf("extra = %+v, want reads %d, writes %d, throttle %d", got, tc.reads, tc.writes, tc.throttle)
			}
		})
	}
}

func TestCountersThatWentDownOrChangedPodGiveNoRate(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	e := newEnv(t, pod)
	fake := newFake()
	e.kubelet = fake
	s := e.sampler()
	fake.set(pod, sixMinSec, true)
	s.Sample(t.Context(), at(base, none))
	fake.set(pod, minuteSec, true)
	s.Sample(t.Context(), at(base, one))
	if err := e.kube.Tracker().Update(podsResource, onNode(webPod(one, nginx127, one), nodeA, uidTwo), nsShop); err != nil {
		t.Fatal(err)
	}
	fake.set(pod, sixMinSec, true)
	s.Sample(t.Context(), at(base, sixMin))
	got, _ := e.extraHour(t, webSeries(one))
	if got.Present != presentStored || got.Samples != three {
		t.Errorf("extra = %+v, want storage and cache only", got)
	}
}

func TestAFailingNodeIsWarnedOnce(t *testing.T) {
	first, second := onNode(webPod(one, nginx127, one), nodeA, uidOne), onNode(webPod(two, nginx127, one), nodeB, uidTwo)
	e := newEnv(t, first, second)
	fake := newFake()
	e.kubelet = fake
	fake.set(first, none, true)
	fake.failing[nodeB] = errInjected
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	s.Sample(t.Context(), at(base, one))
	if got := e.log.warned(kubeletDown); got != one {
		t.Errorf("warned %d times, want once", got)
	}
	if meta := e.mr.HGet(metaKey, metaKubelet); meta != no {
		t.Errorf("meta kubelet = %q, want a node missing", meta)
	}
	delete(fake.failing, nodeB)
	s.Sample(t.Context(), at(base, two))
	fake.failing[nodeB] = errInjected
	s.Sample(t.Context(), at(base, three))
	if got := e.log.warned(kubeletDown); got != two {
		t.Errorf("warned %d times, want again after a recovery", got)
	}
}

func TestWithoutKubeletReaderNoExtraIsWritten(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	e := newEnv(t, pod)
	e.readings = []metricsv1beta1.PodMetrics{reading(pod, cpuLow, "100Mi")}
	s := e.sampler()
	s.Sample(t.Context(), at(base, none))
	if _, ok := e.extraHour(t, webSeries(one)); ok {
		t.Error("an extra hour was written without a kubelet reader")
	}
	if meta := e.mr.HGet(metaKey, metaKubelet); meta != no {
		t.Errorf("meta kubelet = %q, want none", meta)
	}
}

func TestKubeletReadsEndWithinHalfTheInterval(t *testing.T) {
	pod := onNode(webPod(one, nginx127, one), nodeA, uidOne)
	e := newEnv(t, pod)
	fake := newFake()
	e.kubelet = fake
	e.sampler().Sample(t.Context(), at(base, none))
	if len(fake.deadlines) != one || fake.deadlines[none] > e.interval/two {
		t.Errorf("reads left %v, want one read due within %v", fake.deadlines, e.interval/two)
	}
}

func TestAnUnreachedNodeIsNotAskedForItsCounters(t *testing.T) {
	first, second := onNode(webPod(one, nginx127, one), nodeA, uidOne), onNode(webPod(two, nginx127, one), nodeB, uidTwo)
	e := newEnv(t, first, second)
	fake := newFake()
	e.kubelet = fake
	fake.set(first, none, true)
	unreached := &url.Error{Op: "Get", URL: "https://" + nodeB + ":10250/stats/summary", Err: context.DeadlineExceeded}
	fake.failing[nodeB] = fmt.Errorf("kubelet %s %s: %w", nodeB, "/stats/summary", unreached)
	e.sampler().Sample(t.Context(), at(base, none))
	if !slices.Equal(fake.counted, []string{nodeA}) {
		t.Errorf("counters asked of %q, want only the node that answered", fake.counted)
	}
	if got := e.log.warned(kubeletDown); got != one {
		t.Errorf("warned %d times, want the unreached node reported", got)
	}
}
