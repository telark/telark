package runner

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	statushandler "github.com/telark/telark/services/exporter/internal/handlers/status"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/runner"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

const (
	lockReason = "waiting for another exporter to let go of the release ledger"
	auditList  = `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","items":[
{"level":"Metadata","auditID":"a1","stage":"ResponseComplete","verb":"update",
"requestURI":"/api/v1/namespaces/shop/configmaps/web","user":{"username":"jane"},
"objectRef":{"resource":"configmaps","namespace":"shop","name":"web","uid":"u1","resourceVersion":"11"},
"responseStatus":{"code":200},
"requestReceivedTimestamp":"2026-12-23T10:00:00.000000Z","stageTimestamp":"2026-12-23T10:00:01.000000Z",
"annotations":{"audit.k8s.io/truncated":"true"}},
{"level":"Metadata","auditID":"a2","stage":"ResponseComplete","verb":"get",
"requestURI":"/api/v1/namespaces/shop/configmaps/web","user":{"username":"jane"},
"objectRef":{"resource":"configmaps","namespace":"shop","name":"web"},"responseStatus":{"code":200},
"requestReceivedTimestamp":"2026-12-23T10:00:00.000000Z","stageTimestamp":"2026-12-23T10:00:01.000000Z"}]}`
)

func ready(t *testing.T) string {
	t.Helper()
	rec := httptest.NewRecorder()
	statushandler.Readiness(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/status/ready", nil))
	return rec.Body.String()
}

func TestRecordsReachTheLedgerOnceOverARestart(t *testing.T) {
	w := newWorld(t)
	w.start()
	w.send(write(one))
	w.add("not signed")
	got := w.until("stored", func(s *runner.Status) bool { return s.Counters.Writes == one && s.Counters.Refused == one })
	if got.Recorder.State != runner.StateRunning || got.Recorder.LastError != "" || got.Listener != nil || len(got.Keys) != none ||
		got.DiskBytes <= none || got.DiskLimit != limit {
		t.Errorf("status = %+v", got)
	}
	w.stop()
	if state := w.runner.Status().Recorder.State; state != runner.StateStopped {
		t.Errorf("state after Stop = %q", state)
	}
	if found := w.entries(model.EntryWrite); len(found) != one {
		t.Fatalf("writes = %d, want 1", len(found))
	}
	w.send(write(one))
	w.send(write(two))
	w.start()
	w.until("stored again", func(s *runner.Status) bool { return s.Counters.Writes == one })
	w.stop()
	if found := w.entries(model.EntryWrite); len(found) != two {
		t.Errorf("writes after the restart = %d, want 2", len(found))
	}
}

func TestTheStatusIsPlainJSON(t *testing.T) {
	w := newWorld(t)
	w.cfg.Keys.ValueSecret = "no-such-secret"
	w.start()
	got := w.until("key problem", func(s *runner.Status) bool { return s.Recorder.State == runner.StateRunning && len(s.Keys) == one })
	raw, err := json.Marshal(got)
	w.must(err)
	for _, part := range []string{
		`"recorder":{"state":"running","since":"`, `"counters":{"writes":0,`, `"keys":[{"key":"value","state":"missing","secret":"no-such-secret"`,
		`"diskLimit":268435456`,
	} {
		if !strings.Contains(string(raw), part) {
			t.Errorf("no %s in %s", part, raw)
		}
	}
}

func TestOnlyTheLockOfAnotherExporterMakesItUnready(t *testing.T) {
	w := newWorld(t)
	other, err := ledger.Open(w.cfg.Dir, ledger.Options{})
	w.must(err)
	w.start()
	w.reaches(runner.StateWaiting)
	if !runner.Waiting() || !strings.Contains(ready(t), lockReason) {
		t.Errorf("ready while another exporter holds the ledger: %s", ready(t))
	}
	w.must(other.Close())
	if got := w.reaches(runner.StateRunning); got.Recorder.LastError == "" || got.Recorder.LastErrorAt.IsZero() {
		t.Errorf("the reason for the wait is gone: %+v", got.Recorder)
	}
	if runner.Waiting() || strings.Contains(ready(t), lockReason) {
		t.Errorf("still unready: %s", ready(t))
	}
}

// The lock is taken before a long history is read back, and the exporter serves meanwhile.
func TestTheExporterServesAgainOnceItHasTheLock(t *testing.T) {
	w := newWorld(t)
	reading := make(chan struct{})
	w.kube.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		<-reading
		return false, nil, nil
	})
	other, err := ledger.Open(w.cfg.Dir, ledger.Options{})
	w.must(err)
	w.start()
	t.Cleanup(func() { close(reading) })
	w.reaches(runner.StateWaiting)
	w.must(other.Close())
	w.reaches(runner.StateStarting)
	if runner.Waiting() || strings.Contains(ready(t), lockReason) {
		t.Errorf("unready with the lock in hand: %s", ready(t))
	}
}

func TestStopDuringAWaitOpensNothing(t *testing.T) {
	w := newWorld(t)
	other, err := ledger.Open(w.cfg.Dir, ledger.Options{})
	w.must(err)
	w.start()
	w.reaches(runner.StateWaiting)
	w.must(other.Close())
	w.stop()
	if got := w.runner.Status(); got.Recorder.State != runner.StateStopped || got.DiskBytes != none || runner.Waiting() {
		t.Errorf("status after Stop = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(w.cfg.Dir, "pairing")); !os.IsNotExist(err) {
		t.Errorf("Stop opened the consumer once more: %v", err)
	}
}

func TestAFailedStartIsTriedAgain(t *testing.T) {
	w := newWorld(t)
	blocked := filepath.Join(w.cfg.Dir, "pairing")
	w.file(blocked, "a file where a folder belongs")
	w.start()
	if got := w.reaches(runner.StateFailed); got.Recorder.LastError == "" || runner.Waiting() {
		t.Errorf("status = %+v, waiting %v", got, runner.Waiting())
	}
	w.must(os.Remove(blocked))
	w.reaches(runner.StateRunning)
}

func TestNoFolderForValuesIsAFailure(t *testing.T) {
	w := newWorld(t)
	w.file(filepath.Join(w.cfg.Dir, "values"), "a file where a folder belongs")
	w.start()
	if got := w.reaches(runner.StateFailed); got.DiskBytes != none {
		t.Errorf("status = %+v", got)
	}
}

func TestAPanicDoesNotEndTheProcess(t *testing.T) {
	w := newWorld(t)
	w.cfg.Valkey = nil
	w.start()
	if got := w.reaches(runner.StateFailed); !strings.HasPrefix(got.Recorder.LastError, "panic: ") || strings.Contains(got.Recorder.LastError, "\n") {
		t.Errorf("last error = %q", got.Recorder.LastError)
	}
}

func TestAConsumerThatFailedIsOpenedAgain(t *testing.T) {
	w := newWorld(t)
	w.ingest()
	w.start()
	w.hears(runner.StateListening)
	w.add("not signed")
	if code := w.post(auditList); code != http.StatusOK {
		t.Fatalf("webhook = %d", code)
	}
	counted := func(s *runner.Status) bool {
		return s.Counters.Refused == one && s.Counters.Truncated == one && s.Counters.Skipped == one
	}
	w.until("counted", counted)
	head := filepath.Join(w.cfg.Dir, "HEAD")
	right, err := os.ReadFile(filepath.Clean(head))
	w.must(err)
	w.file(head, `{"seq":1,"hash":"of another writer"}`)
	w.send(write(one))
	w.reaches(runner.StateFailed)
	w.file(head, string(right))
	w.reaches(runner.StateRunning)
	w.hears(runner.StateListening)
	if got := w.until("stored", func(s *runner.Status) bool { return s.Counters.Writes == one }); !counted(&got) {
		t.Errorf("the counters started again: %+v", got.Counters)
	}
	w.stop()
	if found := w.entries(model.EntryWrite); len(found) != one {
		t.Errorf("writes = %d, want 1", len(found))
	}
}

func TestNoListenerWithoutTwoTokens(t *testing.T) {
	w := newWorld(t)
	w.ingest()
	w.file(w.cfg.Audit.ImportTokenFile, webhookToken)
	w.start()
	w.reaches(runner.StateRunning)
	if got := w.hears(runner.StateFailed); got.Listener.LastError == "" || runner.Waiting() {
		t.Errorf("listener = %+v", got.Listener)
	}
	if conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", w.cfg.Audit.Addr); err == nil {
		t.Errorf("a listener with one token for both is open: %v", conn.Close())
	}
	w.send(write(one))
	w.until("recorded", func(s *runner.Status) bool { return s.Counters.Writes == one })
	w.file(w.cfg.Audit.ImportTokenFile, importToken)
	w.hears(runner.StateListening)
	if code := w.post(auditList); code != http.StatusOK {
		t.Errorf("webhook = %d", code)
	}
	w.stop()
	if got := w.runner.Status(); got.Listener.State != runner.StateStopped {
		t.Errorf("listener after Stop = %+v", got.Listener)
	}
}

func TestATakenPortIsTriedAgain(t *testing.T) {
	w := newWorld(t)
	w.ingest()
	taken, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", w.cfg.Audit.Addr)
	w.must(err)
	w.start()
	w.hears(runner.StateFailed)
	w.must(taken.Close())
	w.hears(runner.StateListening)
}

func TestStopDuringAWaitOfTheListener(t *testing.T) {
	w := newWorld(t)
	w.ingest()
	w.file(w.cfg.Audit.ImportTokenFile, webhookToken)
	w.start()
	w.hears(runner.StateFailed)
	w.stop()
	if got := w.runner.Status(); got.Listener.State != runner.StateStopped {
		t.Errorf("listener after Stop = %+v", got.Listener)
	}
}

func TestStopGivesUpAtItsDeadline(t *testing.T) {
	w := newWorld(t)
	w.start()
	w.reaches(runner.StateRunning)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	if err := w.runner.Stop(ended); err == nil {
		t.Error("Stop did not tell that the feature still runs")
	}
}
