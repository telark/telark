package registry_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/registry"
	"k8s.io/client-go/kubernetes/fake"
)

func TestCycleWarnsWhenDiscoveryIsAway(t *testing.T) {
	log := &recorder{}
	h := &hub{workErr: errInjected}
	reader := registry.New(registry.Settings{Kube: fake.NewClientset(), Hub: h, Logger: log, Interval: interval})
	reader.Cycle(t.Context())
	if len(h.reports) != none || len(log.warns) != one || log.warns[none] != "[registry] work unreadable: injected" {
		t.Fatalf("reports = %d, warns = %q", len(h.reports), log.warns)
	}
	h.workErr, h.work, h.reportErr = nil, work(nil), errInjected
	reader.Cycle(t.Context())
	if len(log.warns) != two || log.warns[one] != "[registry] report not stored: injected" {
		t.Fatalf("warns = %q", log.warns)
	}
}

func TestCyclePacesDockerHub(t *testing.T) {
	f, transport := newFake(t)
	first := f.publish(t, hubAPI, hubPath, imageConfig())
	h := &hub{work: work(nil, img(hubRepo, first), img(hubRepo, digestOf(nil)), img(repository, digestOf(nil)))}
	settings := registry.Settings{Kube: fake.NewClientset(), Hub: h, Transport: transport, Logger: &recorder{},
		Interval: interval, DockerHubGap: interval}
	reader := registry.New(settings)
	reader.Cycle(t.Context())
	reader.Cycle(t.Context())
	// One Docker Hub image in the gap, however many cycles ask: the other registry is read each time.
	if got := len(h.reports[none].Results); got != two {
		t.Fatalf("first cycle read %d images, want 2", got)
	}
	if got := h.reports[one].Results; len(got) != one || got[none].Repository != repository {
		t.Fatalf("second cycle read %+v, want only %s", got, repository)
	}
}

func TestCycleReadsNoMoreThanABatchAndStopsWhenCanceled(t *testing.T) {
	_, transport := newFake(t)
	images := make([]imagedata.RegistryImage, imagedata.MaxRegistryBatch+one)
	for i := range images {
		images[i] = img(repository, digestOf(nil))
	}
	h := &hub{work: work(nil, images...)}
	if got := len(cycle(t, h, transport).Results); got != imagedata.MaxRegistryBatch {
		t.Fatalf("read %d images, want %d", got, imagedata.MaxRegistryBatch)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	registry.New(registry.Settings{Kube: fake.NewClientset(), Hub: h, Transport: transport, Logger: &recorder{}, Interval: interval}).Cycle(ctx)
	if got := len(h.reports[one].Results); got != none {
		t.Fatalf("a canceled cycle read %d images, want 0", got)
	}
}

// Run reads once at start and once per tick, and stops with its context; the bubble's clock skips the waits.
func TestRunCyclesUntilCanceled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &hub{work: work(nil)}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			registry.New(registry.Settings{Kube: fake.NewClientset(), Hub: h, Logger: &recorder{}, Interval: interval}).Run(ctx)
			close(done)
		}()
		time.Sleep(interval + interval/two)
		cancel()
		<-done
		if len(h.reports) != two {
			t.Fatalf("Run reported %d times, want one at start and one per tick", len(h.reports))
		}
	})
}

func TestHealthAnswersOnlyTheProbes(t *testing.T) {
	for path, want := range map[string]int{
		"/api/v1/status/live": http.StatusOK, "/api/v1/status/ready": http.StatusOK, "/api/v1/inventory": http.StatusNotFound,
	} {
		rec := httptest.NewRecorder()
		registry.Health().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
		if rec.Code != want {
			t.Fatalf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}

func TestTransportDialsNoLoopbackAddress(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	client := &http.Client{Transport: registry.NewTransport(), Timeout: wait}
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("the dial to 127.0.0.1 went through")
	}
	if !strings.Contains(err.Error(), "refused: address 127.0.0.1 is loopback, link-local, multicast or unspecified") {
		t.Fatalf("err = %v", err)
	}
}

func TestTransportTakesNoProxyFromTheEnvironment(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://proxy.example.com:3128")
	if transport := registry.NewTransport(); transport.Proxy != nil {
		t.Error("the transport takes a proxy, whose address the dial would check instead of the registry's")
	}
}
