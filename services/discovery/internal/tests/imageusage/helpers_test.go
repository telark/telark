package imageusage_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
	appsv1 "k8s.io/api/apps/v1"
	autoscalingv2 "k8s.io/api/autoscaling/v2"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
	metricsv1beta1 "k8s.io/metrics/pkg/apis/metrics/v1beta1"
	metricsfake "k8s.io/metrics/pkg/client/clientset/versioned/fake"
)

const (
	none = iota
	one
	two
	three
	four
	five
)

const (
	nginx      = "docker.io/library/nginx"
	nginx125   = "nginx:1.25"
	nginx127   = "nginx:1.27"
	nsShop     = "shop"
	nsPay      = "pay"
	web        = "web"
	api        = "api"
	appName    = "app"
	deployment = "deployment"
	list       = "list"
	pods       = "pods"
	hpas       = "horizontalpodautoscalers"
	hourSec    = 3600
	daySec     = 86400
	interval   = time.Minute
	hourly     = 14 * 24 * time.Hour
	daily      = 90 * 24 * time.Hour
	maxSeries  = 100
	enough     = 24
	week       = 168
	base       = 480000
	cpu100     = 100
	mem100     = 100 << 10
	mem120     = 120 << 10
	limit256   = 256 << 10
	limit512   = 512 << 10
	podHour    = 3600
	samples    = 60
	decimal    = 10
	metricsOn  = "metrics"
	notWritten = "usage rollups not written: image usage store: injected"
	cpuLow     = "100m"
	startHour  = base * hourSec
	metaKey    = "images:ru:meta"
	metaCapped = "capped"
	metaLast   = "lastSampleAt"
	yes        = "1"
	no         = "0"
	high       = "high"
	medium     = "medium"
	low        = "low"
	higher     = "higher"
	lower      = "lower"
	sameAs     = "same"
	noVerdict  = "none"
	tooFew     = "insufficient"
)

var errInjected = errors.New("injected")

type (
	recorder struct {
		mu    sync.Mutex
		warns []string
	}

	env struct {
		mr          *miniredis.Miniredis
		rdb         *goredis.Client
		log         *recorder
		kube        *fake.Clientset
		metrics     *metricsfake.Clientset
		readings    []metricsv1beta1.PodMetrics
		excluded    []string
		excludedErr error
		interval    time.Duration
		maxSeries   int
		kubelet     imageusage.Kubelet
	}

	bucket = imageusage.Bucket

	hours = map[int64]bucket

	judgment struct {
		a, b       hours
		metric     string
		outcome    string
		confidence string
		change     float64
		reasons    []string
	}

	// Fails every command or pipeline that holds a command fail matches.
	hook struct {
		fail func(cmd goredis.Cmder) bool
	}
)

func (*recorder) Info(string) { /* Only warnings are asserted. */ }

func (r *recorder) Warn(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.warns = append(r.warns, msg)
}

func (r *recorder) warned(part string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	count := none
	for _, w := range r.warns {
		if strings.Contains(w, part) {
			count++
		}
	}
	return count
}

func (*hook) DialHook(next goredis.DialHook) goredis.DialHook { return next }

func (h *hook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if h.fail(cmd) {
			cmd.SetErr(errInjected)
			return errInjected
		}
		return next(ctx, cmd)
	}
}

func (h *hook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		for _, cmd := range cmds {
			if h.fail(cmd) {
				return errInjected
			}
		}
		return next(ctx, cmds)
	}
}

// failOn fails the commands of one name on keys of one prefix, from now on.
func (e *env) failOn(name, keyPrefix string) {
	e.rdb.AddHook(&hook{fail: func(cmd goredis.Cmder) bool {
		args := cmd.Args()
		return cmd.Name() == name && len(args) > one && strings.HasPrefix(fmt.Sprint(args[one]), keyPrefix)
	}})
}

func newEnv(t *testing.T, objects ...runtime.Object) *env {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	e := &env{mr: mr, rdb: rdb, log: &recorder{}, kube: fake.NewClientset(objects...), metrics: metricsfake.NewSimpleClientset(),
		interval: interval, maxSeries: maxSeries}
	// The fake tracker files PodMetrics under another resource name, so the list is answered here.
	e.metrics.PrependReactor(list, pods, func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, &metricsv1beta1.PodMetricsList{Items: e.readings}, nil
	})
	return e
}

func (e *env) sampler() *imageusage.Sampler {
	return imageusage.New(imageusage.Settings{
		Kube: e.kube, Metrics: e.metrics, Redis: e.rdb, Logger: e.log, Interval: e.interval, Hourly: hourly, Daily: daily,
		MaxSeries: e.maxSeries, Excluded: e.sees,
		Kubelet: e.kubelet,
	})
}

func (e *env) sees(context.Context) ([]string, error) { return e.excluded, e.excludedErr }

func (e *env) failList(resourceName string) {
	e.kube.PrependReactor(list, resourceName, func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, errInjected })
}

func at(hour int64, minute int) time.Time {
	return time.Unix(hour*hourSec, none).Add(time.Duration(minute) * time.Minute)
}

func digest(n int) string {
	return fmt.Sprintf("sha256:%064x", n)
}

func quantities(cpu, memory string) corev1.ResourceList {
	return corev1.ResourceList{corev1.ResourceCPU: resource.MustParse(cpu), corev1.ResourceMemory: resource.MustParse(memory)}
}

// webPod is replica n of the Deployment shop/web on the given image and digest, started an hour before the base hour.
func webPod(n int, image string, d int) *corev1.Pod {
	name, _, _ := strings.Cut(image, ":")
	yes := true
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Namespace: nsShop, Name: fmt.Sprintf("web-h%d-%d", d, n),
			Labels:          map[string]string{appsv1.DefaultDeploymentUniqueLabelKey: fmt.Sprintf("h%d", d)},
			OwnerReferences: []metav1.OwnerReference{{Kind: "ReplicaSet", Name: fmt.Sprintf("web-h%d", d), Controller: &yes}},
		},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: appName, Image: image, Resources: corev1.ResourceRequirements{
			Requests: quantities("100m", "128Mi"), Limits: quantities("500m", "256Mi"),
		}}}},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning, StartTime: &metav1.Time{Time: at(base-one, none)},
			ContainerStatuses: []corev1.ContainerStatus{{Name: appName, ImageID: name + "@" + digest(d)}},
		},
	}
}

func reading(pod *corev1.Pod, cpu, memory string) metricsv1beta1.PodMetrics {
	return metricsv1beta1.PodMetrics{
		ObjectMeta: metav1.ObjectMeta{Namespace: pod.Namespace, Name: pod.Name},
		Containers: []metricsv1beta1.ContainerMetrics{{Name: appName, Usage: quantities(cpu, memory)}},
	}
}

func series(d int, namespace, name string) string {
	return imagedata.SeriesID(nginx, digest(d), namespace, deployment, name, appName)
}

func webSeries(d int) string {
	return series(d, nsShop, web)
}

func (e *env) bucket(t *testing.T, key string, field int64) (imageusage.Bucket, bool) {
	t.Helper()
	raw, err := e.rdb.HGet(t.Context(), key, strconv.FormatInt(field, decimal)).Result()
	if errors.Is(err, goredis.Nil) {
		return imageusage.Bucket{}, false
	}
	if err != nil {
		t.Fatal(err)
	}
	b, ok := imageusage.DecodeBucket(raw)
	if !ok {
		t.Fatalf("%s[%d] = %q does not decode", key, field, raw)
	}
	return b, true
}

// baseHour is the series' bucket of the base hour, the one the sampler tests write.
func (e *env) baseHour(t *testing.T, id string) imageusage.Bucket {
	t.Helper()
	b, ok := e.bucket(t, imagedata.UsageHourlyKey(id), base)
	if !ok {
		t.Fatalf("no bucket for the base hour of %s", id)
	}
	return b
}

// steady is one replica's full hour at the given memory, with the web pod's requests and limits.
func steady(memKiB uint64) imageusage.Bucket {
	return imageusage.Bucket{
		PodSeconds: podHour, Samples: samples, Pods: one, CPUAvg: cpu100, CPUP95: cpu100, CPUMax: cpu100,
		MemAvg: memKiB, MemP95: memKiB, MemMax: memKiB, CPURequest: cpu100, CPULimit: cpu100, MemRequest: mem100, MemLimit: limit256,
	}
}

func span(from int64, count int, b imageusage.Bucket) hours {
	out := make(hours, count)
	for i := range count {
		out[from+int64(i)] = b
	}
	return out
}

func join(parts ...hours) hours {
	out := hours{}
	for _, part := range parts {
		maps.Copy(out, part)
	}
	return out
}

// seed stores a series as the sampler would: its hours, its place in the repository set and in the index.
func (e *env) seed(t *testing.T, id string, hours hours) {
	t.Helper()
	last := int64(none)
	for hour, b := range hours {
		e.mr.HSet(imagedata.UsageHourlyKey(id), strconv.FormatInt(hour, decimal), b.Encode())
		last = max(last, hour)
	}
	if _, err := e.mr.SAdd(imagedata.UsageRepositoryKey(nginx), id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.mr.ZAdd(imagedata.UsageIndexKey, float64(last*hourSec), id); err != nil {
		t.Fatal(err)
	}
}

func (e *env) compare(t *testing.T, q imageusage.Query) *imageusage.CompareData {
	t.Helper()
	q.Repository = nginx
	data, err := e.sampler().Compare(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func versions() imageusage.Query {
	return imageusage.Query{A: digest(one), B: digest(two)}
}

func verdict(t *testing.T, data *imageusage.CompareData, metric string) imageusage.Verdict {
	t.Helper()
	for _, v := range data.Verdicts {
		if v.Metric == metric {
			return v
		}
	}
	t.Fatalf("no %s verdict in %+v", metric, data.Verdicts)
	return imageusage.Verdict{}
}

func hpa(namespace, name string) *autoscalingv2.HorizontalPodAutoscaler {
	return &autoscalingv2.HorizontalPodAutoscaler{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name},
		Spec: autoscalingv2.HorizontalPodAutoscalerSpec{
			ScaleTargetRef: autoscalingv2.CrossVersionObjectReference{Kind: "Deployment", Name: name},
		},
	}
}

func decodeJSON(t *testing.T, raw string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), into); err != nil {
		t.Fatalf("%q: %v", raw, err)
	}
}
