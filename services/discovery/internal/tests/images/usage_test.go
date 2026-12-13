package images_test

import (
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
)

const (
	sidecar     = "proxy-sidecar"
	cpuUsed     = 100
	cpuSet      = 200
	sidecarUsed = 5
	sidecarSet  = 20
	memoryUsed  = 128 * mib
	memoryLimit = 256 * mib
)

func quantities(cpu, memory string) corev1.ResourceList {
	list := corev1.ResourceList{}
	if cpu != "" {
		list[corev1.ResourceCPU] = resource.MustParse(cpu)
	}
	if memory != "" {
		list[corev1.ResourceMemory] = resource.MustParse(memory)
	}
	return list
}

func reading(p *corev1.Pod, container, cpu, memory string) metricsv1beta1.PodMetrics {
	return metricsv1beta1.PodMetrics{
		ObjectMeta: metav1.ObjectMeta{Namespace: p.Namespace, Name: p.Name},
		Containers: []metricsv1beta1.ContainerMetrics{{Name: container, Usage: quantities(cpu, memory)}},
	}
}

func sized(p *corev1.Pod, requests, limits corev1.ResourceList) *corev1.Pod {
	p.Spec.Containers[none].Resources = corev1.ResourceRequirements{Requests: requests, Limits: limits}
	return p
}

// Each version carries what metrics-server read of its containers at the pass, against the requests and limits of
// those containers that set one; a version without a reading carries none.
func TestPassRecordsLiveUsagePerVersion(t *testing.T) {
	e := newEnv(t)
	first := sized(webPod(one, nginx127, one), quantities("100m", "128Mi"), quantities("200m", "256Mi"))
	second := sized(webPod(two, nginx127, one), quantities("300m", ""), nil)
	other := webPod(three, nginx125, two)
	e.readings = []metricsv1beta1.PodMetrics{reading(first, appName, "50m", "64Mi"), reading(second, appName, "150m", "192Mi")}
	c := e.pass(t, first, second, other)
	want := &imagedata.VersionUsage{
		Containers: two, Used: imagedata.Resources{CPUMillis: cpuUsed, MemoryBytes: memoryUsed},
		Requests: imagedata.Resources{CPUMillis: cpuSet, MemoryBytes: memoryUsed},
		Limits:   imagedata.Resources{CPUMillis: cpuSet, MemoryBytes: memoryLimit},
	}
	same(t, "usage", e.version(t, nginx, digest(one)).Usage, want)
	if got := e.version(t, nginx, digest(two)).Usage; got != nil {
		t.Errorf("a version without a reading carries %+v", got)
	}
	for _, v := range repository(t, c).Data.Versions {
		if v.Digest == digest(one) {
			same(t, "the repository read's usage", v.Usage, want)
		}
	}

	// The pods move on to 1.25: the version no pod runs keeps its record without usage.
	e.readings = []metricsv1beta1.PodMetrics{reading(other, appName, "10m", "8Mi")}
	e.pass(t, other)
	if got := e.version(t, nginx, digest(one)).Usage; got != nil {
		t.Errorf("a version no pod runs carries %+v", got)
	}
}

func TestPassReadsAnInitContainersSpec(t *testing.T) {
	e := newEnv(t)
	p := deployed(nsShop, web, one, ctr{name: sidecar, image: nginx127, id: registryID(nginx127, one), init: true})
	p.Spec.InitContainers[none].Resources.Requests = quantities("20m", "")
	e.readings = []metricsv1beta1.PodMetrics{reading(p, sidecar, "5m", "")}
	e.pass(t, p)
	want := &imagedata.VersionUsage{Containers: one, Used: imagedata.Resources{CPUMillis: sidecarUsed},
		Requests: imagedata.Resources{CPUMillis: sidecarSet}}
	same(t, "usage", e.version(t, nginx, digest(one)).Usage, want)
}

// Without metrics-server the pass still writes the inventory, with no usage, and says why.
func TestPassWithoutMetricsServer(t *testing.T) {
	e := newEnv(t)
	e.metricsErr = errInjected
	e.pass(t, webPod(one, nginx127, one))
	if got := e.version(t, nginx, digest(one)); got.Pods != one || got.Usage != nil {
		t.Fatalf("version = %+v", got)
	}
	if got := e.log.lastWarn(); got != "[images] metrics-server unreadable, the versions carry no live usage: injected" {
		t.Fatalf("warn = %q", got)
	}
}
