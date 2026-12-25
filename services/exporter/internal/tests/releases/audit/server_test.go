package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases/ingest"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	webhookToken = "webhook-token"
	importToken  = "import-token"
	jsonType     = "application/json"
	linesType    = "application/x-ndjson"
	waitLimit    = time.Minute
	slowLimit    = 300 * time.Millisecond
)

type sink struct {
	mutex   sync.Mutex
	err     error
	entered chan struct{}
	release chan struct{}
	batches [][]model.Event
}

type header struct {
	name, value string
}

var named = header{ingest.HeaderImporter, importer}

func (s *sink) Take(_ context.Context, events []model.Event) error {
	if s.entered != nil {
		s.entered <- struct{}{}
		<-s.release
	}
	s.mutex.Lock()
	defer s.mutex.Unlock()
	if s.err == nil {
		s.batches = append(s.batches, events)
	}
	return s.err
}

type listener struct {
	url    string
	addr   string
	files  audit.Config
	client *http.Client
	server *audit.Server
}

func config(t *testing.T, ca *authority) audit.Config {
	t.Helper()
	directory := t.TempDir()
	cfg := audit.Config{
		CertFile: filepath.Join(directory, "tls.crt"), KeyFile: filepath.Join(directory, "tls.key"),
		WebhookTokenFile: filepath.Join(directory, "webhook"), ImportTokenFile: filepath.Join(directory, "import"),
	}
	ca.issue(t, one, cfg.CertFile, cfg.KeyFile)
	write(t, cfg.WebhookTokenFile, webhookToken+newline)
	write(t, cfg.ImportTokenFile, importToken)
	return cfg
}

func start(t *testing.T, target audit.Sink, tune func(*http.Server)) listener {
	t.Helper()
	ca := newAuthority(t)
	cfg := config(t, ca)
	server, err := audit.NewServer(cfg, target)
	if err != nil {
		t.Fatal(err)
	}
	if tune != nil {
		tune(server.Server)
	}
	open, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, one)
	go func() { served <- server.ServeTLS(open, "", "") }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-served; !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("serve: %v", err)
		}
	})
	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{TLSClientConfig: ca.trusted()}}
	t.Cleanup(client.CloseIdleConnections)
	return listener{url: "https://" + open.Addr().String(), addr: open.Addr().String(), files: cfg, client: client, server: server}
}

func (l listener) post(t *testing.T, path, token, kind string, body io.Reader, headers ...header) (status int, answer string) {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, l.url+path, body)
	if err != nil {
		t.Error(err)
		return none, ""
	}
	request.Header.Set("Content-Type", kind)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	for _, extra := range headers {
		request.Header.Set(extra.name, extra.value)
	}
	response, err := l.client.Do(request)
	if err != nil {
		t.Error(err)
		return none, ""
	}
	defer func() { _ = response.Body.Close() }()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		t.Error(err)
	}
	return response.StatusCode, strings.TrimSpace(string(text))
}

func TestBothRoutesStoreTheirBatches(t *testing.T) {
	target := &sink{}
	l := start(t, target, nil)
	good, bad := encode(t, event()), encode(t, event(code(http.StatusConflict)))
	status, answer := l.post(t, ingest.PathWebhook, webhookToken, jsonType+"; charset=utf-8", strings.NewReader(list(good, bad)))
	equal(t, "webhook status", status, http.StatusOK)
	equal(t, "webhook receipt", answer, `{"accepted":1,"skipped":1}`)
	status, answer = l.post(t, ingest.PathImport, importToken, linesType, strings.NewReader(good+newline+good+"\nx\n"), named)
	equal(t, "import status", status, http.StatusOK)
	var receipt ingest.Receipt
	if err := json.Unmarshal([]byte(answer), &receipt); err != nil {
		t.Fatal(err)
	}
	equal(t, "import receipt", receipt, ingest.Receipt{Accepted: two, Skipped: 1})
	if len(target.batches) != two {
		t.Fatalf("batches: %+v", target.batches)
	}
	equal(t, "webhook input", target.batches[none][none].Input, model.InputWebhook)
	equal(t, "webhook importer", target.batches[none][none].Importer, "")
	equal(t, "import input", target.batches[one][none].Input, model.InputFile)
	equal(t, "import importer", target.batches[one][one].Importer, importer)
	equal(t, "skipped events", l.server.Skipped(), two)
}

func TestRefusedRequests(t *testing.T) {
	target := &sink{}
	l := start(t, target, nil)
	body := list(encode(t, event()))
	tooLarge := `{"kind":"EventList","items":["` + strings.Repeat("x", ingest.MaxBodyBytes) + `"]}`
	// A list of small items: under -race the decoder spends a minute on one value the size of the limit.
	item := `"` + strings.Repeat("y", 4<<10) + `"`
	oversized := list(slices.Repeat([]string{item}, ingest.MaxBodyBytes/len(item)+one)...)
	cases := map[string]struct {
		path, token, kind, body string
		headers                 []header
		want                    int
	}{
		"no token": {ingest.PathWebhook, "", jsonType, body, nil, http.StatusUnauthorized},
		"another scheme": {ingest.PathWebhook, "", jsonType, body,
			[]header{{"Authorization", "Basic " + webhookToken}}, http.StatusUnauthorized},
		"part of the token":       {ingest.PathWebhook, webhookToken[:otherDigit], jsonType, body, nil, http.StatusUnauthorized},
		"import token on webhook": {ingest.PathWebhook, importToken, jsonType, body, nil, http.StatusUnauthorized},
		"webhook token on import": {ingest.PathImport, webhookToken, linesType, body, []header{named}, http.StatusUnauthorized},
		"import without a name":   {ingest.PathImport, importToken, linesType, body, nil, http.StatusBadRequest},
		"lines on the webhook":    {ingest.PathWebhook, webhookToken, linesType, body, nil, http.StatusUnsupportedMediaType},
		"no content type":         {ingest.PathWebhook, webhookToken, "", body, nil, http.StatusUnsupportedMediaType},
		"compressed": {ingest.PathWebhook, webhookToken, jsonType, body,
			[]header{{"Content-Encoding", "gzip"}}, http.StatusUnsupportedMediaType},
		"not a list":               {ingest.PathWebhook, webhookToken, jsonType, "{}", nil, http.StatusBadRequest},
		"over the body limit":      {ingest.PathWebhook, webhookToken, jsonType, oversized, nil, http.StatusRequestEntityTooLarge},
		"line over the body limit": {ingest.PathImport, importToken, linesType, tooLarge, []header{named}, http.StatusRequestEntityTooLarge},
		"another path":             {"/other", webhookToken, jsonType, body, nil, http.StatusNotFound},
		"post to the health check": {ingest.PathHealth, webhookToken, jsonType, body, nil, http.StatusMethodNotAllowed},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			status, _ := l.post(t, c.path, c.token, c.kind, strings.NewReader(c.body), c.headers...)
			equal(t, statusLabel, status, c.want)
		})
	}
	equal(t, "stored batches", len(target.batches), none)
}

func TestHealthNeedsNoToken(t *testing.T) {
	l := start(t, &sink{}, nil)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, l.url+ingest.PathHealth, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := l.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	equal(t, statusLabel, response.StatusCode, http.StatusOK)
}

func TestAnUnstoredBatchIsAskedForAgain(t *testing.T) {
	l := start(t, &sink{err: errors.New("disk full")}, nil)
	status, answer := l.post(t, ingest.PathWebhook, webhookToken, jsonType, strings.NewReader(list(encode(t, event()))))
	equal(t, statusLabel, status, http.StatusServiceUnavailable)
	if strings.Contains(answer, "disk full") {
		t.Errorf("the answer names the cause: %q", answer)
	}
}

func TestASlowClientLosesItsSlot(t *testing.T) {
	l := start(t, &sink{}, func(server *http.Server) { server.ReadTimeout = slowLimit })
	reader, writer := io.Pipe()
	defer func() { _ = writer.Close() }()
	go func() { _, _ = writer.Write([]byte(`{"kind":"EventList",`)) }()
	status, _ := l.post(t, ingest.PathWebhook, webhookToken, jsonType, reader)
	equal(t, "slow status", status, http.StatusServiceUnavailable)
	status, _ = l.post(t, ingest.PathWebhook, webhookToken, jsonType, strings.NewReader(list()))
	equal(t, "next status", status, http.StatusOK)
}

// The webhook keeps its own four slots, whatever the imports do.
func TestBusySlots(t *testing.T) {
	const webhookSlots, slots = 4, 5
	target := &sink{entered: make(chan struct{}, slots+one), release: make(chan struct{})}
	l := start(t, target, nil)
	var group sync.WaitGroup
	send := func(want int) {
		group.Go(func() {
			status, _ := l.post(t, ingest.PathWebhook, webhookToken, jsonType, strings.NewReader(list()))
			equal(t, "webhook status", status, want)
		})
	}
	group.Go(func() {
		status, _ := l.post(t, ingest.PathImport, importToken, linesType, strings.NewReader(""), named)
		equal(t, "import status", status, http.StatusOK)
	})
	await(t, target.entered)
	status, _ := l.post(t, ingest.PathImport, importToken, linesType, strings.NewReader(""), named)
	equal(t, "second import", status, http.StatusTooManyRequests)
	for range webhookSlots {
		send(http.StatusOK)
		await(t, target.entered)
	}
	status, _ = l.post(t, ingest.PathWebhook, webhookToken, jsonType, strings.NewReader(list()))
	equal(t, "webhook beyond the slots", status, http.StatusTooManyRequests)
	close(target.release)
	group.Wait()
}

func await(t *testing.T, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(waitLimit):
		t.Fatal("no batch reached the sink")
	}
}

func TestAServerNeedsItsFiles(t *testing.T) {
	ca := newAuthority(t)
	cases := map[string]struct {
		spoil func(*testing.T, *audit.Config)
		want  string
	}{
		"no webhook token":   {func(_ *testing.T, c *audit.Config) { c.WebhookTokenFile = missingFile }, "read the webhook token: "},
		"no import token":    {func(_ *testing.T, c *audit.Config) { c.ImportTokenFile = missingFile }, "read the import token: "},
		"empty token":        {func(t *testing.T, c *audit.Config) { write(t, c.ImportTokenFile, " \n") }, "the token file is empty"},
		"one token for both": {func(_ *testing.T, c *audit.Config) { c.ImportTokenFile = c.WebhookTokenFile }, "are the same"},
		"no certificate":     {func(_ *testing.T, c *audit.Config) { c.CertFile = missingFile }, "load the TLS certificate: "},
		"another private key": {func(t *testing.T, c *audit.Config) {
			ca.issue(t, two, filepath.Join(t.TempDir(), "x"), c.KeyFile)
		}, "load the TLS certificate: "},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := config(t, ca)
			c.spoil(t, &cfg)
			if _, err := audit.NewServer(cfg, &sink{}); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want %q", err, c.want)
			}
		})
	}
}

func TestTheCertificateReloads(t *testing.T) {
	ca := newAuthority(t)
	cfg := config(t, ca)
	server, err := audit.NewServer(cfg, &sink{})
	if err != nil {
		t.Fatal(err)
	}
	served := func() []byte {
		pair, err := server.TLSConfig.GetCertificate(nil)
		if err != nil {
			t.Fatal(err)
		}
		return pair.Certificate[none]
	}
	first := served()
	touch := func(ahead time.Duration) { stamp(t, time.Now().Add(ahead), cfg.CertFile, cfg.KeyFile) }

	write(t, cfg.CertFile, "half a certificate")
	touch(time.Hour)
	if !bytes.Equal(served(), first) {
		t.Error("a broken certificate replaced the working one")
	}
	ca.issue(t, two, cfg.CertFile, cfg.KeyFile)
	touch(two * time.Hour)
	second := served()
	if bytes.Equal(second, first) {
		t.Error("the new certificate is not served")
	}
	remove(t, cfg.CertFile)
	if !bytes.Equal(served(), second) {
		t.Error("a missing certificate replaced the working one")
	}
}
