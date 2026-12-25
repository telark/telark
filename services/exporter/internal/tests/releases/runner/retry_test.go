package runner

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/runner"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8stesting "k8s.io/client-go/testing"
)

const (
	checks  = 3
	rounds  = 3
	health  = "GET /healthz HTTP/1.1\r\nHost: telark\r\n\r\n"
	failure = "a broken listener"
)

var errBroken = errors.New(failure)

func TestAPanicInTheKeyCheckIsTriedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// The clock of the bubble stands still while anything waits for a network.
		w := worldWith(t, &redis.Options{MaxRetries: -1, Dialer: func(context.Context, string, string) (net.Conn, error) {
			return nil, net.ErrClosed
		}})
		var broken atomic.Bool
		var panics atomic.Int32
		w.kube.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
			if broken.Load() {
				panics.Add(one)
				panic(failure)
			}
			return false, nil, nil
		})
		w.start()
		w.reaches(runner.StateRunning)
		broken.Store(true)
		time.Sleep(checks * time.Minute)
		if got := w.runner.Status(); panics.Load() < checks || got.Recorder.State != runner.StateRunning || got.Recorder.LastError != "" {
			t.Errorf("after %d panics: %+v", panics.Load(), got.Recorder)
		}
		broken.Store(false)
		w.must(w.kube.CoreV1().Secrets(namespace).Delete(t.Context(), valueSecret, metav1.DeleteOptions{}))
		time.Sleep(time.Minute)
		if got := w.runner.Status(); len(got.Keys) != one || got.Keys[none].State != keys.StateMissing {
			t.Errorf("the keys are no longer checked: %+v", got.Keys)
		}
	})
}

func TestTheListenerIsTriedAgainAfterAPanic(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		began := time.Now()
		var runs int
		var failures []string
		runner.Retry(ctx, func() error {
			switch runs++; runs {
			case one:
				panic(failure)
			case two:
				return errBroken
			default:
				cancel()
				return ctx.Err()
			}
		}, func(err error) { failures = append(failures, err.Error()) })
		if len(failures) != two || failures[none] != "panic: "+failure || failures[one] != failure {
			t.Errorf("failures = %q", failures)
		}
		if waited := time.Since(began); waited != 3*time.Second {
			t.Errorf("waited %s, want 1s and then 2s", waited)
		}
	})
}

// The context stays the same, as it does over the retries of one session.
func TestAListenerThatFailsByItselfLeavesNothingOpen(t *testing.T) {
	w := newWorld(t)
	w.ingest()
	for range rounds {
		server, err := audit.NewServer(*w.cfg.Audit, nil)
		w.must(err)
		open, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", server.Addr)
		w.must(err)
		ended := make(chan error, one)
		go func() { ended <- runner.Serve(t.Context(), server, open) }()
		conn := w.connect()
		w.must(open.Close())
		select {
		case err := <-ended:
			if err == nil || errors.Is(err, http.ErrServerClosed) {
				t.Errorf("error = %v, want why the listener failed", err)
			}
		case <-time.After(waitLimit):
			t.Fatal("the failed listener never ended")
		}
		w.must(conn.SetReadDeadline(time.Now().Add(waitLimit)))
		if _, err := conn.Read(make([]byte, one)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("the connection is still open: %v", err)
		}
		w.must(conn.NetConn().Close())
		// Shutdown refuses to serve again only once the hook ran.
		if err := server.Serve(open); !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("the hook did not run: %v", err)
		}
	}
}

// connect leaves an idle connection behind one answered request.
func (w *world) connect() *tls.Conn {
	w.t.Helper()
	dialer := tls.Dialer{Config: &tls.Config{RootCAs: w.roots, MinVersion: tls.VersionTLS12}}
	raw, err := dialer.DialContext(w.t.Context(), "tcp", w.cfg.Audit.Addr)
	w.must(err)
	conn, ok := raw.(*tls.Conn)
	if !ok {
		w.t.Fatalf("connection = %T", raw)
	}
	_, err = conn.Write([]byte(health))
	w.must(err)
	answer, err := http.ReadResponse(bufio.NewReader(conn), nil)
	w.must(err)
	_, err = io.Copy(io.Discard, answer.Body)
	w.must(errors.Join(err, answer.Body.Close()))
	return conn
}
