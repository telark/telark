package kubelet_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/kcore/kubelet"
	"k8s.io/client-go/rest"
)

const (
	none         = 0
	one          = 1
	minute       = 60
	ns           = "shop"
	podName      = "web-1"
	app          = "app"
	bearer       = "Bearer " + token
	token        = "reader-token-1"
	ownToken     = "discovery-token"
	loopback     = "127.0.0.1"
	summaryPath  = "/stats/summary"
	cadvisorPath = "/metrics/cadvisor"
	elsewhere    = "https://127.0.0.1/elsewhere"
	summaryBody  = `{"node":{"nodeName":"n1"},"pods":[
		{"podRef":{"name":"web-1","namespace":"shop"},
		 "containers":[{"name":"app","rootfs":{"usedBytes":1024},"logs":{"usedBytes":2048}},{"name":"side"}],
		 "volume":[{"name":"data","usedBytes":4096,"pvcRef":{"name":"data","namespace":"shop"}},{"name":"tmp","usedBytes":8192}]}]}`
	cadvisorBody = `# HELP container_cpu_cfs_periods_total Number of elapsed enforcement period intervals.
# TYPE container_cpu_cfs_periods_total counter
container_cpu_cfs_periods_total{container="app",namespace="shop",pod="web-1"} 100 1700000000000
container_cpu_cfs_throttled_periods_total{container="app",namespace="shop",pod="web-1"} 25
container_fs_reads_total{container="app",device="/dev/sda",namespace="shop",pod="web-1"} 10
container_fs_reads_total{container="app",device="/dev/sdb",namespace="shop",pod="web-1"} 5
container_fs_writes_total{container="app",device="/dev/sda",namespace="shop",pod="web-1"} 7
container_fs_reads_total{container="",device="/dev/sda",namespace="shop",pod="web-1"} 20
container_fs_reads_total{container="",device="/dev/sdb",namespace="shop",pod="web-1"} 6
container_fs_writes_total{container="",device="/dev/sda",namespace="shop",pod="web-1"} 9
container_fs_reads_total{container="POD",device="/dev/sda",namespace="shop",pod="web-1"} 1
container_memory_cache{container="app",namespace="shop",pod="web-1"} 4096
container_memory_cache{container="POD",namespace="shop",pod="web-1"} 1
container_memory_cache{container="",namespace="shop",pod="web-1"} 2
container_memory_working_set_bytes{container="app",namespace="shop",pod="web-1"} 999
container_network_receive_bytes_total{container="",interface="eth0",namespace="shop",pod="web-1"} 1000
container_network_receive_bytes_total{container="app",interface="eth0",namespace="shop",pod="web-1"} 900
container_network_receive_bytes_total{container="",interface="eth1",namespace="shop",pod="web-1"} 500
container_network_transmit_bytes_total{interface="eth0",namespace="shop",pod="web-1"} 300
container_network_receive_packets_total{interface="eth0",namespace="shop",pod="web-1"} 40
container_network_transmit_packets_total{interface="eth0",namespace="shop",pod="web-1"} 30
container_network_receive_errors_total{interface="eth0",namespace="shop",pod="web-1"} 1
container_network_transmit_errors_total{interface="eth0",namespace="shop",pod="web-1"} 2
container_network_receive_packets_dropped_total{interface="eth0",namespace="shop",pod="web-1"} 3
container_network_transmit_packets_dropped_total{interface="eth0",namespace="shop",pod="web-1"} 4
container_memory_cache{container="app",namespace="other",pod="db-0"} 8
container_memory_cache{container="app",namespace="shop",pod="web-1",image="a\"b\\c\nd"} 4096
container_memory_cache{container="app",namespace="shop",pod="web-1" broken
container_memory_cache{container="app",namespace="shop",pod="web-1"} NaN
container_memory_cache{container="app",namespace="shop",pod="web-1"} -1
container_memory_cache{container="app",namespace="shop",pod="web-1"}
container_memory_cache{container=app} 1
container_memory_cache{container="app
container_memory_cache{
container_memory_cache{container=
container_memory_cache 5

container_fs_writes_total{container="app",device="/dev/sdb",namespace="shop",pod="web-1"} 0
`
)

var webPod = kubelet.PodRef{Namespace: ns, Name: podName}

type env struct {
	server *httptest.Server
	port   int
	ca     []byte
	auth   []string
}

func newEnv(t *testing.T, handler http.HandlerFunc) *env {
	t.Helper()
	e := &env{}
	e.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.auth = append(e.auth, r.Header.Get("Authorization"))
		handler(w, r)
	}))
	t.Cleanup(e.server.Close)
	tcp, ok := e.server.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatal("listener is not TCP")
	}
	e.port = tcp.Port
	e.ca = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.server.Certificate().Raw})
	return e
}

func (e *env) client(t *testing.T, cfg *rest.Config, insecure bool) *kubelet.Client {
	t.Helper()
	client, err := kubelet.NewClient(cfg, newMinter().tokens(), e.port, insecure)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func (e *env) verified(t *testing.T) *kubelet.Client {
	t.Helper()
	return e.client(t, &rest.Config{TLSClientConfig: rest.TLSClientConfig{CAData: e.ca}}, false)
}

func serve(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Like the kubelet: the summary answers 406 to any type but JSON.
		switch {
		case r.URL.Path == summaryPath && r.Header.Get("Accept") != "application/json":
			w.WriteHeader(http.StatusNotAcceptable)
		case r.URL.Path == summaryPath, r.URL.Path == cadvisorPath:
			_, _ = w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}
}

func TestStorageReadsContainersAndClaims(t *testing.T) {
	e := newEnv(t, serve(summaryBody))
	storage, err := e.verified(t).Storage(t.Context(), loopback)
	if err != nil {
		t.Fatal(err)
	}
	want := kubelet.Storage{webPod: fixture[kubelet.PodStorage](t, `{"Containers":{"app":3072,"side":0},"Volumes":4096}`)}
	if !reflect.DeepEqual(storage, want) {
		t.Errorf("storage = %+v, want %+v", storage, want)
	}
	if !slices.Equal(e.auth, []string{bearer}) {
		t.Errorf("authorization = %q, want the bearer token", e.auth)
	}
}

func TestCountersKeepTheNamedSeriesOfKeptPods(t *testing.T) {
	e := newEnv(t, serve(cadvisorBody))
	counters, err := e.verified(t).Counters(t.Context(), loopback, func(ref kubelet.PodRef) bool { return ref.Namespace == ns })
	if err != nil {
		t.Fatal(err)
	}
	pod := counters[webPod]
	if pod == nil || len(counters) != one {
		t.Fatalf("counters = %+v, want web-1 only", counters)
	}
	want := map[string]*kubelet.ContainerCounters{app: fixture[*kubelet.ContainerCounters](t,
		`{"CFSPeriods":100,"CFSThrottled":25,"CFS":true,"Reads":15,"Writes":7,"IO":true,"PageCache":4096,"Cache":true}`)}
	if !reflect.DeepEqual(pod.Containers, want) {
		t.Errorf("containers = %+v, want %+v", pod.Containers, want)
	}
	network := fixture[*kubelet.NetworkCounters](t, `{"RxBytes":1500,"TxBytes":300,"RxPackets":40,"TxPackets":30,"Errors":3,"Drops":7}`)
	if !reflect.DeepEqual(pod.Network, network) {
		t.Errorf("network = %+v, want %+v", pod.Network, network)
	}
	if io := fixture[*kubelet.ContainerCounters](t, `{"Reads":26,"Writes":9,"IO":true}`); !reflect.DeepEqual(pod.IO, io) {
		t.Errorf("pod IO = %+v, want %+v", pod.IO, io)
	}
}

func TestCountersWithoutNetworkSeries(t *testing.T) {
	e := newEnv(t, serve(`container_memory_cache{container="app",namespace="shop",pod="web-1"} 1`+"\n"))
	counters, err := e.verified(t).Counters(t.Context(), loopback, func(kubelet.PodRef) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if pod := counters[webPod]; pod == nil || pod.Network != nil {
		t.Errorf("counters = %+v, want no network", counters)
	}
}

func TestKubeletAnswersRefused(t *testing.T) {
	long := `container_memory_cache{container="` + strings.Repeat("a", 70<<10) + `"} 1` + "\n"
	// 32 KiB comment lines: millions of short ones keep a -race run parsing past the client's timeout.
	comments := strings.Repeat("#"+strings.Repeat(" ", 32<<10-2)+"\n", 1<<10+1)
	cases := []struct {
		name    string
		handler http.HandlerFunc
		host    string
		read    func(context.Context, *kubelet.Client, string) error
		want    string
	}{
		{name: "status", handler: http.NotFound, host: loopback, read: readStorage, want: "answered HTTP 404"},
		{name: "redirect", handler: func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, elsewhere, http.StatusFound)
		}, host: loopback, read: readStorage, want: "redirects are not followed"},
		{name: "decode", handler: serve(`{"pods":`), host: loopback, read: readStorage, want: "decode"},
		{name: "summary too large", handler: serve(`{"pods":[` + strings.Repeat(" ", 16<<20) + `]}`), host: loopback, read: readStorage,
			want: "more than 16777216 bytes"},
		{name: "metrics too large", handler: serve(comments), host: loopback, read: readCounters,
			want: "more than 33554432 bytes"},
		{name: "line too long", handler: serve(long), host: loopback, read: readCounters, want: "token too long"},
		{name: "host", handler: serve(summaryBody), host: "node-1\nforged", read: readStorage, want: `"node-1\nforged" is not an IP address`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, tc.handler)
			err := tc.read(t.Context(), e.verified(t), tc.host)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func readStorage(ctx context.Context, c *kubelet.Client, host string) error {
	_, err := c.Storage(ctx, host)
	return err
}

func readCounters(ctx context.Context, c *kubelet.Client, host string) error {
	_, err := c.Counters(ctx, host, func(kubelet.PodRef) bool { return true })
	return err
}

func TestServingCertificateIsVerified(t *testing.T) {
	e := newEnv(t, serve(summaryBody))
	wrongCA := &rest.Config{TLSClientConfig: rest.TLSClientConfig{CAData: otherCA(t)}}
	if _, err := e.client(t, wrongCA, false).Storage(t.Context(), loopback); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Errorf("err = %v, want a certificate error", err)
	}
	if len(e.auth) != none {
		t.Errorf("the token reached an unverified kubelet: %q", e.auth)
	}
	if _, err := e.client(t, wrongCA, true).Storage(t.Context(), loopback); err != nil {
		t.Errorf("insecure read: %v", err)
	}
}

// otherCA is a self-signed CA that signed nothing the test server holds; every httptest server shares one certificate.
func otherCA(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(one), Subject: pkix.Name{CommonName: "other"}, IsCA: true, BasicConstraintsValid: true,
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestNewClientRefusesAnUnreadableCA(t *testing.T) {
	cfg := &rest.Config{TLSClientConfig: rest.TLSClientConfig{CAFile: filepath.Join(t.TempDir(), "missing")}}
	if _, err := kubelet.NewClient(cfg, newMinter().tokens(), one, false); err == nil || !strings.Contains(err.Error(), "kubelet transport") {
		t.Errorf("err = %v, want a transport error", err)
	}
}

func TestCountersSince(t *testing.T) {
	earlier := fixture[kubelet.NetworkCounters](t, `{"RxBytes":100,"TxBytes":50,"RxPackets":10,"TxPackets":5,"Errors":1,"Drops":2}`)
	later := fixture[kubelet.NetworkCounters](t, `{"RxBytes":700,"TxBytes":110,"RxPackets":70,"TxPackets":35,"Errors":7,"Drops":8}`)
	want := fixture[kubelet.NetworkCounters](t, `{"RxBytes":10,"TxBytes":1,"RxPackets":1,"TxPackets":0.5,"Errors":0.1,"Drops":0.1}`)
	if got, ok := later.Since(&earlier, minute); !ok || got != want {
		t.Errorf("network since = %+v %v, want %+v", got, ok, want)
	}
	for _, reset := range fixture[[]kubelet.NetworkCounters](t, `[{"RxBytes":1},{"RxBytes":100,"TxBytes":1},
		{"RxBytes":100,"TxBytes":50,"RxPackets":1},{"RxBytes":100,"TxBytes":50,"RxPackets":10,"TxPackets":1},
		{"RxBytes":100,"TxBytes":50,"RxPackets":10,"TxPackets":5},{"RxBytes":100,"TxBytes":50,"RxPackets":10,"TxPackets":5,"Errors":1}]`) {
		if _, ok := reset.Since(&earlier, minute); ok {
			t.Errorf("%+v since %+v counted a reset counter", reset, earlier)
		}
	}
	before := fixture[kubelet.ContainerCounters](t, `{"Reads":10,"Writes":20,"CFSPeriods":100,"CFSThrottled":10,"IO":true}`)
	after := fixture[kubelet.ContainerCounters](t, `{"Reads":70,"Writes":140,"CFSPeriods":160,"CFSThrottled":25,"IO":true}`)
	rates := fixture[kubelet.ContainerRates](t, `{"Reads":1,"Writes":2,"IO":true,"Throttled":15,"Periods":60}`)
	if got, ok := after.Since(&before, minute); !ok || got != rates {
		t.Errorf("container since = %+v %v, want %+v", got, ok, rates)
	}
	for _, reset := range fixture[[]kubelet.ContainerCounters](t, `[{"Reads":1},{"Reads":10,"Writes":1},
		{"Reads":10,"Writes":20,"CFSPeriods":1},{"Reads":10,"Writes":20,"CFSPeriods":100,"CFSThrottled":1}]`) {
		if _, ok := reset.Since(&before, minute); ok {
			t.Errorf("%+v since %+v counted a reset counter", reset, before)
		}
	}
}

// fixture decodes the test's expectations from JSON, which keeps their numbers readable as data.
func fixture[T any](t *testing.T, text string) T {
	t.Helper()
	var out T
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}
