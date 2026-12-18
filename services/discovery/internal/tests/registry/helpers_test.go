package registry_test

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/registry"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8sruntime "k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	host            = "example.com"
	authHost        = "auth.example.com"
	cdnHost         = "10.1.2.3"
	hubAPI          = "registry-1.docker.io"
	hubAuth         = "auth.docker.io"
	repoPath        = "team/app"
	repository      = host + "/" + repoPath
	hubRepo         = "docker.io/library/nginx"
	hubPath         = "library/nginx"
	manifests       = "/manifests/"
	blobs           = "/blobs/"
	v2              = "/v2/"
	tokenPath       = "/token"
	realmHeader     = `Bearer realm="https://auth.example.com/token",service="example.com",scope="repository:team/app:pull,push"`
	authHeader      = "Www-Authenticate"
	authorize       = "Authorization"
	bearerToken     = "Bearer t0ken"
	created         = "2026-01-02T03:04:05Z"
	createdUnix     = 1767323045
	source          = "https://github.com/example/app"
	revision        = "abc123"
	authors         = "Ops <test@example.com>"
	secretNS        = "team-a"
	secretName      = "regcred"
	username        = "robot"
	password        = "s3cret"
	basicPair       = "Basic cm9ib3Q6czNjcmV0"
	layerSize       = 1000
	osLinux         = "linux"
	interval        = time.Hour
	wait            = 5 * time.Second
	none            = 0
	one             = 1
	two             = 2
	negative        = -1
	oversize        = 5 << 20
	mib             = 1 << 20
	maxInt64        = 1<<63 - 1
	platformUnknown = "unknown"
)

var errInjected = errors.New("injected")

type (
	seen struct {
		host          string
		path          string
		authorization string
	}

	// One TLS server stands in for every host: the transport dials it whatever the name.
	registryFake struct {
		mu     sync.Mutex
		routes map[string]http.HandlerFunc
		calls  []seen
	}

	hub struct {
		work      *imagedata.RegistryWork
		workErr   error
		reportErr error
		pullable  *imagedata.ScanPulls
		pullsErr  error
		reports   []*imagedata.RegistryReport
	}

	recorder struct {
		warns []string
	}

	layer struct {
		Size int64 `json:"size"`
	}

	config struct {
		Digest string `json:"digest"`
		Size   int64  `json:"size"`
	}

	manifest struct {
		Config config  `json:"config"`
		Layers []layer `json:"layers"`
	}

	platform struct {
		OS           string `json:"os"`
		Architecture string `json:"architecture"`
	}

	entry struct {
		Digest   string    `json:"digest"`
		Platform *platform `json:"platform,omitempty"`
	}

	index struct {
		Manifests []entry `json:"manifests"`
	}
)

func (*recorder) Info(string) { /* The reader logs no info in a cycle. */ }

func (r *recorder) Warn(msg string) { r.warns = append(r.warns, msg) }

func (h *hub) RegistryWork() (*imagedata.RegistryWork, error) { return h.work, h.workErr }

func (h *hub) RegistryPulls([]string) (*imagedata.ScanPulls, error) { return h.pullable, h.pullsErr }

func (h *hub) ReportRegistry(report *imagedata.RegistryReport) error {
	h.reports = append(h.reports, report)
	return h.reportErr
}

func (f *registryFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.calls = append(f.calls, seen{host: r.Host, path: r.URL.Path, authorization: r.Header.Get(authorize)})
	route := f.routes[r.Host+r.URL.Path]
	f.mu.Unlock()
	if route == nil {
		http.NotFound(w, r)
		return
	}
	route(w, r)
}

func (f *registryFake) on(key string, route http.HandlerFunc) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.routes[key] = route
}

func (f *registryFake) sent(hostName, path string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, call := range f.calls {
		if call.host == hostName && call.path == path {
			out = append(out, call.authorization)
		}
	}
	return out
}

func newFake(t *testing.T) (*registryFake, http.RoundTripper) {
	t.Helper()
	f := &registryFake{routes: map[string]http.HandlerFunc{}}
	server := httptest.NewTLSServer(f)
	t.Cleanup(server.Close)
	pool := x509.NewCertPool()
	pool.AddCert(server.Certificate())
	addr := server.Listener.Addr().String()
	return f, &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: host, MinVersion: tls.VersionTLS12},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: wait}).DialContext(ctx, network, addr)
		},
	}
}

func digestOf(raw []byte) string {
	sum := sha256.Sum256(raw)
	return imagedata.DigestPrefix + hex.EncodeToString(sum[:])
}

func encode(t *testing.T, v any) (raw []byte, digest string) {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw, digestOf(raw)
}

func serve(raw []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(raw) }
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func imageConfig() map[string]any {
	return map[string]any{
		"created": created, "os": osLinux, "architecture": runtime.GOARCH,
		"config": map[string]any{"Labels": map[string]string{
			"org.opencontainers.image.source": source, "org.opencontainers.image.revision": revision,
			"org.opencontainers.image.authors": authors,
		}},
	}
}

// publish serves an image's config and manifest under apiHost and returns the manifest's digest.
func (f *registryFake) publish(t *testing.T, apiHost, path string, cfg any) string {
	t.Helper()
	rawConfig, configDigest := encode(t, cfg)
	rawManifest, digest := encode(t, manifest{
		Config: config{Digest: configDigest, Size: int64(len(rawConfig))}, Layers: []layer{{Size: layerSize}, {Size: layerSize}},
	})
	f.on(apiHost+v2+path+blobs+configDigest, serve(rawConfig))
	f.on(apiHost+v2+path+manifests+digest, serve(rawManifest))
	return digest
}

func secretRef() *telarkconfig.SecretRef {
	return &telarkconfig.SecretRef{Namespace: secretNS, Name: secretName}
}

func pullSecret(t *testing.T, auths map[string]any) *corev1.Secret {
	t.Helper()
	raw, _ := encode(t, map[string]any{"auths": auths})
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: secretNS, Name: secretName},
		Type:       corev1.SecretTypeDockerConfigJson,
		Data:       map[string][]byte{corev1.DockerConfigJsonKey: raw},
	}
}

func login(server string) map[string]any {
	return map[string]any{server: map[string]string{"username": username, "password": password}}
}

func work(ref *telarkconfig.SecretRef, images ...imagedata.RegistryImage) *imagedata.RegistryWork {
	return &imagedata.RegistryWork{Secret: ref, Images: images}
}

func img(repo, digest string) imagedata.RegistryImage {
	return imagedata.RegistryImage{Repository: repo, Digest: digest}
}

// cycle runs one cycle and returns the report the hub got.
func cycle(t *testing.T, h *hub, transport http.RoundTripper, objects ...k8sruntime.Object) *imagedata.RegistryReport {
	t.Helper()
	reader := registry.New(registry.Settings{
		Kube: fake.NewClientset(objects...), Hub: h, Transport: transport, Logger: &recorder{}, Interval: interval,
	})
	reader.Cycle(t.Context())
	if len(h.reports) == none {
		t.Fatal("no report")
	}
	return h.reports[len(h.reports)-one]
}

func stateOf(t *testing.T, report *imagedata.RegistryReport) string {
	t.Helper()
	if len(report.Results) != one {
		t.Fatalf("results = %d, want 1", len(report.Results))
	}
	return report.Results[none].Meta.State
}
