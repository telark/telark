package audit

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"
	"testing/synctest"
	"time"

	"github.com/telark/telark/cmd/telark/internal/audit"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"github.com/telark/telark/internal/releases/ingest"
	"k8s.io/apimachinery/pkg/runtime"
	auditinternal "k8s.io/apiserver/pkg/apis/audit"
	auditv1 "k8s.io/apiserver/pkg/apis/audit/v1"
	"k8s.io/apiserver/plugin/pkg/audit/fake"
	"k8s.io/apiserver/plugin/pkg/audit/truncate"
)

const (
	tooDeep    = 10_001
	spare      = 4
	filler     = "a"
	eventStart = `{"kind":"Event","apiVersion":"audit.k8s.io/v1","auditID":"write","verb":"create","requestObject":`
	eventEnd   = "}"
)

type pipes chan net.Conn

func (p pipes) Accept() (net.Conn, error) {
	conn, open := <-p
	if !open {
		return nil, net.ErrClosed
	}
	return conn, nil
}

func (p pipes) Close() error {
	close(p)
	return nil
}

func (pipes) Addr() net.Addr { return &net.UnixAddr{} }

// send runs an import over in-memory connections, inside a bubble whose fake clock skips the waits.
func send(ctx context.Context, t *testing.T, target *listener, token string, file io.Reader) (counts audit.Counts, stderr string, err error) {
	t.Helper()
	ca := newAuthority(t)
	conns := make(pipes)
	server := &http.Server{
		Handler: target, ReadHeaderTimeout: time.Minute, ErrorLog: log.New(io.Discard, "", none),
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{ca.issue(t, []string{listenerHost})}},
	}
	go func() { _ = server.ServeTLS(conns, "", "") }()
	defer func() { _ = server.Close() }()
	roots := x509.NewCertPool()
	roots.AddCert(ca.certificate)
	dial := func(context.Context, string, string) (net.Conn, error) {
		near, far := net.Pipe()
		conns <- far
		return near, nil
	}
	trust := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: listenerHost}
	var notices strings.Builder
	sender := audit.NewSender(dial, trust, token, importer, &notices)
	defer sender.Close()
	counts, err = sender.Import(ctx, file)
	return counts, notices.String(), err
}

func TestABatchIsSentAgainUnchanged(t *testing.T) {
	cases := map[string]int{
		"busy": http.StatusTooManyRequests, "not stored": http.StatusServiceUnavailable, "lost answer": lost, "garbled answer": garbled,
		"cut answer": cut,
	}
	for name, status := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				target := &listener{answers: []int{status, status}}
				start := time.Now()
				counts, stderr, err := send(t.Context(), t, target, importToken, strings.NewReader(createEvent))
				testutil.Equal(t, errorLabel, err, nil)
				testutil.Equal(t, acceptedLabel, counts.Accepted, one)
				testutil.Equal(t, "waited", time.Since(start), three*time.Second)
				testutil.Contains(t, stderrLabel, stderr, "The batch was not stored, trying again in 2s: ")
				testutil.Equal(t, batchesLabel, strings.Join(target.batches, "|"), strings.Repeat(createEvent+"\n|", two)+createEvent+lineEnd)
			})
		})
	}
}

func TestAListenerThatStaysAwayEndsTheImport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		busy := make([]int, 20)
		for i := range busy {
			busy[i] = http.StatusServiceUnavailable
		}
		target := &listener{answers: busy}
		start := time.Now()
		counts, _, err := send(t.Context(), t, target, importToken, strings.NewReader(createEvent))
		if err == nil {
			t.Fatal("the import passed")
		}
		testutil.Equal(t, errorLabel, err.Error(), "the audit listener answered 503 Service Unavailable: send the batch again")
		testutil.Equal(t, acceptedLabel, counts.Accepted, none)
		testutil.Equal(t, "waited", time.Since(start), 127*time.Second)
		testutil.Equal(t, batchesLabel, len(target.batches), 8)
	})
}

func TestARefusalIsNotRetried(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, stderr, err := send(t.Context(), t, &listener{}, "another-token", strings.NewReader(createEvent))
		if err == nil {
			t.Fatal("the import passed")
		}
		testutil.Equal(t, errorLabel, err.Error(), "the audit listener answered 401 Unauthorized: invalid token")
		testutil.Equal(t, stderrLabel, stderr, "")
	})
}

func TestBatchesStayWithinTheListenersLimits(t *testing.T) {
	long := eventStart + quote + strings.Repeat(filler, three<<20) + quote + eventEnd
	largest := eventStart + quote + strings.Repeat(filler, ingest.MaxBodyBytes-len(eventStart+eventEnd)-spare) + quote + eventEnd
	many := make([]string, ingest.MaxEvents+one)
	for i := range many {
		many[i] = createEvent
	}
	cases := map[string]struct {
		lines    []string
		accepted int
		batches  int
		refused  int
	}{
		"bytes":           {lines: []string{long, long, createEvent}, accepted: three, batches: two},
		"events":          {lines: many, accepted: len(many), batches: two},
		"longest line":    {lines: []string{createEvent, largest, createEvent}, accepted: three, batches: three},
		"too long a line": {lines: []string{createEvent, largest + " ", createEvent}, accepted: two, batches: one, refused: two},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				target := &listener{}
				counts, _, err := send(t.Context(), t, target, importToken, strings.NewReader(strings.Join(test.lines, lineEnd)))
				testutil.Equal(t, errorLabel, err, nil)
				testutil.Equal(t, acceptedLabel, counts.Accepted, test.accepted)
				testutil.Equal(t, batchesLabel, len(target.batches), test.batches)
				testutil.Equal(t, "first refused", counts.FirstRefused, test.refused)
			})
		})
	}
}

func TestWhichLinesAreEvents(t *testing.T) {
	deep := strings.Repeat("[", tooDeep) + strings.Repeat("]", tooDeep)
	cases := map[string]struct {
		line    string
		refused int
		cut     int
	}{
		"cut by the API server": {line: cutEvent, cut: one},
		// Refusing it would let its author hide the change.
		"nested past encoding/json's limit": {line: eventStart + deep + eventEnd},
		"cut":                               {line: strings.TrimSuffix(createEvent, eventEnd), refused: one},
		"another kind":                      {line: `{"kind":"Policy","apiVersion":"audit.k8s.io/v1","auditID":"a"}`, refused: one},
		"another version":                   {line: `{"kind":"Event","apiVersion":"audit.k8s.io/v1beta1","auditID":"a"}`, refused: one},
		"no audit ID":                       {line: `{"kind":"Event","apiVersion":"audit.k8s.io/v1"}`, refused: one},
		"a field of another type":           {line: `{"kind":5}`, refused: one},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				counts, _, err := send(t.Context(), t, &listener{}, importToken, strings.NewReader(test.line))
				testutil.Equal(t, errorLabel, err, nil)
				testutil.Equal(t, "refused", counts.Refused, test.refused)
				testutil.Equal(t, acceptedLabel, counts.Accepted, one-test.refused)
				testutil.Equal(t, "cut", counts.Cut, test.cut)
			})
		})
	}
}

// The API server keeps the name of its mark to itself, so its own code marks an event here.
func TestTheAPIServerMarksACutEvent(t *testing.T) {
	marked := &marks{}
	limits := truncate.Config{MaxEventSize: maxEventBytes, MaxBatchSize: maxEventBytes}
	object := &runtime.Unknown{Raw: []byte(quote + strings.Repeat(filler, maxEventBytes) + quote), ContentType: runtime.ContentTypeJSON}
	truncate.NewBackend(marked, limits, auditv1.SchemeGroupVersion).ProcessEvents(
		&auditinternal.Event{Level: auditinternal.LevelRequestResponse, ResponseObject: object},
		&auditinternal.Event{Level: auditinternal.LevelRequestResponse})
	testutil.Equal(t, "events", len(marked.events), two)
	for i, want := range []bool{true, false} {
		_, cut := marked.events[i].Annotations[ingest.TruncatedKey]
		testutil.Equal(t, "cut", cut, want)
	}
}

type marks struct {
	fake.Backend
	events []*auditinternal.Event
}

func (m *marks) ProcessEvents(events ...*auditinternal.Event) bool {
	m.events = append(m.events, events...)
	return true
}

func TestAStoppedImportCountsOnlyTheCutEventsItSent(t *testing.T) {
	long := eventStart + quote + strings.Repeat(filler, constants.AuditBatchBytes) + quote + eventEnd
	synctest.Test(t, func(t *testing.T) {
		target := &listener{answers: []int{http.StatusOK, http.StatusBadRequest}}
		counts, _, err := send(t.Context(), t, target, importToken, strings.NewReader(strings.Join([]string{cutEvent, long, cutEvent}, lineEnd)))
		if err == nil {
			t.Fatal("the import passed")
		}
		testutil.Equal(t, "cut", counts.Cut, one)
	})
}

func TestAFileThatCannotBeReadEndsTheImport(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, _, err := send(t.Context(), t, &listener{}, importToken, iotest.ErrReader(testutil.ErrWrite))
		testutil.Equal(t, "cause", errors.Is(err, testutil.ErrWrite), true)
		testutil.Contains(t, errorLabel, err.Error(), "read the audit log: ")
	})
}

func TestAStoppedImportKeepsItsCounts(t *testing.T) {
	long := eventStart + quote + strings.Repeat(filler, three<<20) + quote + eventEnd
	synctest.Test(t, func(t *testing.T) {
		target := &listener{answers: []int{http.StatusOK, http.StatusBadRequest}}
		counts, _, err := send(t.Context(), t, target, importToken, strings.NewReader(strings.Join([]string{long, long, long}, lineEnd)))
		if err == nil {
			t.Fatal("the import passed")
		}
		testutil.Equal(t, acceptedLabel, counts.Accepted, one)
		testutil.Equal(t, batchesLabel, len(target.batches), two)
	})
}

func TestCtrlCEndsTheWaitForARetry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second/two)
		defer cancel()
		target := &listener{answers: []int{http.StatusServiceUnavailable}}
		_, _, err := send(ctx, t, target, importToken, strings.NewReader(createEvent))
		testutil.Equal(t, errorLabel, err, context.DeadlineExceeded)
		testutil.Equal(t, batchesLabel, len(target.batches), one)
	})
}
