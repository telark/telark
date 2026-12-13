package images_test

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	corev1 "k8s.io/api/core/v1"
)

const (
	mib         = 1 << 20
	smallPods   = 500
	largePods   = 5000
	namespaces  = 25
	podsPerApp  = 5
	minorTags   = 3
	envoyImage  = "envoyproxy/envoy:v1.30.1"
	sampleEvery = time.Millisecond
)

func heapMB() float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / mib
}

func benchPods(n int) []*corev1.Pod {
	sidecar := ctr{name: "sidecar", image: envoyImage, id: registryID(envoyImage, one)}
	pods := make([]*corev1.Pod, n)
	for i := range pods {
		workload := i % (n / podsPerApp)
		image := fmt.Sprintf("team/app%03d:1.%d", workload, i%minorTags)
		pods[i] = deployed(fmt.Sprintf("ns%02d", i%namespaces), fmt.Sprintf("app%03d", workload), i, app(image, workload), sidecar)
	}
	return pods
}

// The fake clientset ignores Limit, so the whole cluster comes back as one page: an upper bound on what a 500-pod page holds.
func BenchmarkPass(b *testing.B) {
	for _, n := range []int{smallPods, largePods} {
		b.Run(fmt.Sprintf("pods=%d", n), func(b *testing.B) {
			mr := miniredis.RunT(b)
			e := &env{mr: mr, rdb: goredis.NewClient(&goredis.Options{Addr: mr.Addr()}), log: &recorder{}, interval: interval}
			defer func() { _ = e.rdb.Close() }()
			c := e.collector(benchPods(n)...)
			runtime.GC()
			base, peak := heapMB(), 0.0
			done, stopped := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(stopped)
				for {
					select {
					case <-done:
						return
					case <-time.After(sampleEvery):
						peak = max(peak, heapMB()-base)
					}
				}
			}()
			b.ReportAllocs()
			for b.Loop() {
				c.Pass(b.Context())
			}
			close(done)
			<-stopped
			b.ReportMetric(peak, "peak-heap-MB")
		})
	}
}
