package images_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	appresource "github.com/telark/telark/internal/data/resources/application"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	restshared "github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/services/discovery/internal/core/images"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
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
	six
	seven
	eight
	nine
)

const (
	nginx          = "docker.io/library/nginx"
	redisRepo      = "docker.io/library/redis"
	corednsRepo    = "docker.io/library/coredns"
	hgetall        = "hgetall"
	metaName       = "meta"
	proxy          = "proxy"
	garbled        = "garbled"
	brokenJSON     = "{"
	farFuture      = 1 << 40
	nginx127       = "nginx:1.27"
	nginx125       = "nginx:1.25"
	redis74        = "redis:7.4"
	tag127         = "1.27"
	nsShop         = "shop"
	nsPay          = "pay"
	nsSystem       = "kube-system"
	web            = "web"
	api            = "api"
	appName        = "app"
	appField       = "c/app"
	kindDeployment = "deployment"
	webKey         = "images:wc:shop/deployment/web"
	metaTruncated  = "truncated"
	metaPods       = "pods"
	yes            = "1"
	no             = "0"
	listURL        = "/api/v1/inventory"
	hourSec        = 3600
	retention      = 168 * time.Hour
	interval       = 5 * time.Minute
	releaseNS      = "telark"
	nilApp         = "answered-empty"
)

var errInjected = errors.New("injected")

type (
	recorder struct {
		mu    sync.Mutex
		infos []string
		warns []string
	}

	env struct {
		mr          *miniredis.Miniredis
		rdb         *goredis.Client
		log         *recorder
		excluded    []string
		excludedErr error
		listErr     error
		interval    time.Duration
		secret      *telarkconfig.SecretRef
		secretErr   error
		apps        []*appresource.Application
		appsErr     error
		account     string
		// nil readings and no error: the collector runs without metrics-server.
		readings   []metricsv1beta1.PodMetrics
		metricsErr error
		// nil: no scanner is installed.
		scanning    *telarkconfig.ScanningConfig
		scanningErr error
		scanner     images.Scanner
	}

	ctr struct {
		name     string
		image    string
		id       string
		init     bool
		restarts int32
		oom      bool
	}

	// Fails every command or pipeline that holds a command fail matches, and counts the field writes it lets through.
	hook struct {
		fail   func(cmd goredis.Cmder) bool
		writes int
	}
)

func (r *recorder) Info(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.infos = append(r.infos, msg)
}

func (r *recorder) Warn(msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.warns = append(r.warns, msg)
}

func (r *recorder) passes() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.infos)
}

func (r *recorder) lastWarn() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.warns[max(len(r.warns)-one, none):], "")
}

func (*hook) DialHook(next goredis.DialHook) goredis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) { return next(ctx, network, addr) }
}

func (h *hook) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if h.fail != nil && h.fail(cmd) {
			cmd.SetErr(errInjected)
			return errInjected
		}
		return next(ctx, cmd)
	}
}

func (h *hook) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		for _, cmd := range cmds {
			if h.fail != nil && h.fail(cmd) {
				return errInjected
			}
			if cmd.Name() == "hset" && cmd.Args()[one] != imagedata.MetaKey {
				h.writes++
			}
		}
		return next(ctx, cmds)
	}
}

func on(name, keyPrefix string) func(goredis.Cmder) bool {
	return func(cmd goredis.Cmder) bool {
		args := cmd.Args()
		return cmd.Name() == name && (keyPrefix == "" || (len(args) > one && strings.HasPrefix(fmt.Sprint(args[one]), keyPrefix)))
	}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	mr := miniredis.RunT(t)
	rdb := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return &env{mr: mr, rdb: rdb, log: &recorder{}, interval: interval}
}

func (e *env) collector(pods ...*corev1.Pod) *images.Collector {
	objects := make([]runtime.Object, len(pods))
	for i, p := range pods {
		objects[i] = p
	}
	kube := fake.NewClientset(objects...)
	if e.listErr != nil {
		kube.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) { return true, nil, e.listErr })
	}
	settings := images.Settings{
		Kube: kube, Redis: e.rdb, Logger: e.log, Interval: e.interval, Retention: retention,
		Excluded:       func(context.Context) ([]string, error) { return e.excluded, e.excludedErr },
		RegistrySecret: func(context.Context) (*telarkconfig.SecretRef, error) { return e.secret, e.secretErr },
		ReaderAccount:  e.account, Namespace: releaseNS,
		Applications: func() ([]*appresource.Application, error) { return e.apps, e.appsErr },
		Application:  e.application,
	}
	if e.readings != nil || e.metricsErr != nil {
		metrics := metricsfake.NewSimpleClientset()
		metrics.PrependReactor("list", "pods", func(k8stesting.Action) (bool, runtime.Object, error) {
			return true, &metricsv1beta1.PodMetricsList{Items: e.readings}, e.metricsErr
		})
		settings.Metrics = metrics
	}
	if e.scanning != nil {
		settings.Scanning = func(context.Context) (*telarkconfig.ScanningConfig, error) { return e.scanning, e.scanningErr }
		settings.Scanner = e.scanner
	}
	return images.New(settings)
}

func (e *env) pass(t *testing.T, pods ...*corev1.Pod) *images.Collector {
	t.Helper()
	c := e.collector(pods...)
	c.Pass(t.Context())
	return c
}

func (e *env) hash(t *testing.T, key string) map[string]string {
	t.Helper()
	out, err := e.rdb.HGetAll(t.Context(), key).Result()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func record[T any](t *testing.T, e *env, key, field string) T {
	t.Helper()
	var v T
	raw, ok := e.hash(t, key)[field]
	if !ok {
		t.Fatalf("%s has no field %q", key, field)
	}
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (e *env) container(t *testing.T, namespace, kind, name, field string) imagedata.ContainerImage {
	t.Helper()
	return record[imagedata.ContainerImage](t, e, imagedata.WorkloadKey(namespace, kind, name), field)
}

func (e *env) version(t *testing.T, repository, digest string) imagedata.Version {
	t.Helper()
	return record[imagedata.Version](t, e, imagedata.RepositoryKey(repository), digest)
}

func (e *env) summary(t *testing.T, repository string) imagedata.RepositorySummary {
	t.Helper()
	return record[imagedata.RepositorySummary](t, e, imagedata.SummaryKey, repository)
}

func (e *env) history(t *testing.T) []imagedata.DigestEvent {
	t.Helper()
	raws, err := e.rdb.LRange(t.Context(), imagedata.HistoryKey(nginx), none, -one).Result()
	if err != nil {
		t.Fatal(err)
	}
	out := make([]imagedata.DigestEvent, len(raws))
	for i, raw := range raws {
		if err := json.Unmarshal([]byte(raw), &out[i]); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func (e *env) meta(t *testing.T) map[string]string {
	t.Helper()
	return e.hash(t, imagedata.MetaKey)
}

func digest(n int) string {
	return fmt.Sprintf("sha256:%064x", n)
}

func registryID(image string, n int) string {
	name, _, _ := strings.Cut(image, ":")
	return name + "@" + digest(n)
}

func app(image string, n int) ctr {
	return ctr{name: appName, image: image, id: registryID(image, n)}
}

func pod(namespace, name string, owner *metav1.OwnerReference, containers ...ctr) *corev1.Pod {
	p := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name, UID: types.UID(namespace + "/" + name)}}
	if owner != nil {
		p.OwnerReferences = []metav1.OwnerReference{*owner}
	}
	for _, c := range containers {
		status := corev1.ContainerStatus{Name: c.name, ImageID: c.id, RestartCount: c.restarts}
		if c.oom {
			status.LastTerminationState.Terminated = &corev1.ContainerStateTerminated{Reason: "OOMKilled"}
		}
		if c.init {
			p.Spec.InitContainers = append(p.Spec.InitContainers, corev1.Container{Name: c.name, Image: c.image})
			p.Status.InitContainerStatuses = append(p.Status.InitContainerStatuses, status)
			continue
		}
		p.Spec.Containers = append(p.Spec.Containers, corev1.Container{Name: c.name, Image: c.image})
		p.Status.ContainerStatuses = append(p.Status.ContainerStatuses, status)
	}
	return p
}

func controller(kind, name string) *metav1.OwnerReference {
	yes := true
	return &metav1.OwnerReference{Kind: kind, Name: name, Controller: &yes}
}

// A Deployment's pod `<deployment>-h1-<n>` is owned by the ReplicaSet `<deployment>-h1` and carries its template hash.
func deployed(namespace, deployment string, n int, containers ...ctr) *corev1.Pod {
	p := pod(namespace, fmt.Sprintf("%s-h1-%d", deployment, n), controller("ReplicaSet", deployment+"-h1"), containers...)
	p.Labels = map[string]string{appsv1.DefaultDeploymentUniqueLabelKey: "h1"}
	return p
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

func webPod(n int, image string, d int) *corev1.Pod {
	return deployed(nsShop, web, n, app(image, d))
}

func (e *env) web(t *testing.T) imagedata.ContainerImage {
	t.Helper()
	return e.container(t, nsShop, kindDeployment, web, appField)
}

func named(count int) []ctr {
	containers := make([]ctr, count)
	for i := range containers {
		containers[i] = ctr{name: fmt.Sprintf("c%02d", i), image: nginx127, id: registryID(nginx127, one)}
	}
	return containers
}

// exclude changes the excluded namespaces and stamps the stored inventory as collected under them, as if the last
// pass had run before a pod of theirs was listed: what the reads filter then comes from the stored rows alone.
func (e *env) exclude(t *testing.T, namespaces ...string) {
	t.Helper()
	other := newEnv(t)
	other.excluded = namespaces
	other.pass(t)
	e.excluded = namespaces
	e.mr.HSet(imagedata.MetaKey, imagedata.MetaExcluded, other.meta(t)[imagedata.MetaExcluded])
}

func (e *env) lastPass(t *testing.T) int64 {
	t.Helper()
	at, err := e.rdb.HGet(t.Context(), imagedata.MetaKey, imagedata.MetaLastPassAt).Int64()
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// application answers like the exporter client: the listed application, ErrNotFound for an unknown name.
func (e *env) application(name string) (*appresource.Application, error) {
	if e.appsErr != nil {
		return nil, e.appsErr
	}
	if name == nilApp {
		return nil, nil
	}
	for _, a := range e.apps {
		if a.Name == name {
			return a, nil
		}
	}
	return nil, restshared.ErrNotFound
}
