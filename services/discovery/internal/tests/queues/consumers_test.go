package queues

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	dataconstants "github.com/telark/telark/internal/data/constants"
	appresource "github.com/telark/telark/internal/data/resources/application"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/queues"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const (
	signingKey = "test-events-signing-key"
	replica    = "discovery-1"
	restarted  = "discovery-1-again"
	waitFor    = 10 * time.Second
	queuedMsg  = "queued"
	patchPath  = "/applications/shop"
	createPath = "/applications"
	settle     = 100 * time.Millisecond
	none       = 0
	one        = 1
)

// The exporter host is a fixed cluster DNS name, so the test swaps the default transport the rest client dials through.
type heldExporter struct {
	reached chan string
	release chan struct{}
	missing bool
}

func (h *heldExporter) RoundTrip(r *http.Request) (*http.Response, error) {
	h.reached <- r.Method + " " + r.URL.Path
	<-h.release
	answer := http.StatusOK
	if h.missing && r.Method == http.MethodPatch {
		answer = http.StatusNotFound
	}
	return &http.Response{
		StatusCode: answer, Header: http.Header{}, Request: r,
		Body: io.NopCloser(strings.NewReader(`{"status":200}`)),
	}, nil
}

func newEnv(t *testing.T) (*redis.Client, *heldExporter) {
	t.Helper()
	t.Setenv(dataconstants.EnvEventsSigningKey, signingKey)
	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	exporter := &heldExporter{reached: make(chan string, constants.ApplyWorkerQueueSize), release: make(chan struct{})}
	original := http.DefaultTransport
	http.DefaultTransport = exporter
	t.Cleanup(func() { http.DefaultTransport = original })
	return rdb, exporter
}

func queue(t *testing.T, rdb *redis.Client) {
	t.Helper()
	entry, ok := xauthz.SignRedisEntry(signingKey, appresource.UpdatesStream, `{"name":"shop","spec":{}}`)
	testutil.Equal(t, "signed", ok, true)
	args := &redis.XAddArgs{Stream: appresource.UpdatesStream, Values: map[string]any{appresource.UpdateField: entry}}
	if err := rdb.XAdd(t.Context(), args).Err(); err != nil {
		t.Fatal(err)
	}
}

func awaitCall(t *testing.T, exporter *heldExporter, method, path string) {
	t.Helper()
	select {
	case call := <-exporter.reached:
		if !strings.HasPrefix(call, method) || !strings.HasSuffix(call, path) {
			t.Fatalf("call = %s, want %s %s", call, method, path)
		}
	case <-time.After(waitFor):
		t.Fatal("the update never reached the exporter")
	}
}

func TestARestartStartsNoSecondPairAndStopWaitsForTheApply(t *testing.T) {
	rdb, exporter := newEnv(t)
	queue(t, rdb)
	var consumers queues.Consumers
	consumers.Start(rdb, replica)
	consumers.Start(rdb, restarted)
	awaitCall(t, exporter, http.MethodPatch, patchPath)

	wait := consumers.Stop(waitFor)
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait()
	}()
	select {
	case <-done:
		t.Fatal("the wait ended before the apply did")
	case <-time.After(settle):
	}
	close(exporter.release)
	testutil.Within(t, "the drain", done)

	testutil.Equal(t, queuedMsg, rdb.XLen(t.Context(), appresource.UpdatesStream).Val(), none)
	members, err := rdb.XInfoConsumers(t.Context(), appresource.UpdatesStream, appresource.UpdatesGroup).Result()
	if err != nil || len(members) != one || members[none].Name != replica {
		t.Fatalf("consumers = %v (%v), want %s alone", members, err, replica)
	}
}

func TestAnApplyPastTheTimeoutIsLeftPending(t *testing.T) {
	rdb, exporter := newEnv(t)
	queue(t, rdb)
	var consumers queues.Consumers
	consumers.Start(rdb, replica)
	awaitCall(t, exporter, http.MethodPatch, patchPath)

	consumers.Stop(settle)()
	testutil.Equal(t, queuedMsg, rdb.XLen(t.Context(), appresource.UpdatesStream).Val(), one)
	close(exporter.release)
	consumers.Stop(waitFor)()
}

func TestAnUnknownApplicationIsCreated(t *testing.T) {
	rdb, exporter := newEnv(t)
	exporter.missing = true
	close(exporter.release)
	queue(t, rdb)
	var consumers queues.Consumers
	consumers.Start(rdb, replica)
	awaitCall(t, exporter, http.MethodPatch, patchPath)
	awaitCall(t, exporter, http.MethodPost, createPath)
	consumers.Stop(waitFor)()
	testutil.Equal(t, queuedMsg, rdb.XLen(t.Context(), appresource.UpdatesStream).Val(), none)
}

// A bootstrap can still wait for Valkey when the process is told to stop.
func TestNothingStartsAfterStop(t *testing.T) {
	rdb, _ := newEnv(t)
	var consumers queues.Consumers
	consumers.Stop(waitFor)()
	consumers.Start(rdb, replica)
	time.Sleep(settle)
	testutil.Equal(t, "streams", rdb.Exists(t.Context(), appresource.UpdatesStream).Val(), none)
}
