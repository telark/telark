package runner

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/runner"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

const (
	namespace    = "telark"
	valueSecret  = "value-key"
	hashSecret   = "hash-key"
	signingKey   = "a signing key of the tests, long enough"
	webhookToken = "webhook-token"
	importToken  = "import-token"
	limit        = 256 << 20
	base         = 10
	waitLimit    = 20 * time.Second
	pollPause    = 10 * time.Millisecond
	fileMode     = 0o600

	none = 0
	one  = 1
	two  = 2
)

type world struct {
	t      *testing.T
	valkey *miniredis.Miniredis
	kube   *fake.Clientset
	roots  *x509.CertPool
	cfg    runner.Config
	runner *runner.Runner
}

func newWorld(t *testing.T) *world {
	t.Helper()
	valkey := miniredis.RunT(t)
	w := worldWith(t, &redis.Options{Addr: valkey.Addr(), MaxRetries: -1})
	w.valkey = valkey
	return w
}

func worldWith(t *testing.T, valkey *redis.Options) *world {
	t.Helper()
	w := &world{t: t}
	client := redis.NewClient(valkey)
	t.Cleanup(func() { w.must(client.Close()) })
	w.kube = fake.NewClientset(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: valueSecret, Namespace: namespace}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: hashSecret, Namespace: namespace}},
	)
	w.cfg = runner.Config{Dir: t.TempDir(), MaxBytes: limit, Valkey: client,
		Keys: keys.Config{Secrets: w.kube.CoreV1().Secrets(namespace), ValueSecret: valueSecret, HashSecret: hashSecret, SigningKey: signingKey}}
	return w
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) start() {
	w.runner = runner.Start(w.cfg)
	w.t.Cleanup(w.stop)
}

func (w *world) stop() {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	w.must(w.runner.Stop(ctx))
}

func (w *world) until(what string, reached func(s *runner.Status) bool) runner.Status {
	w.t.Helper()
	for deadline := time.Now().Add(waitLimit); ; time.Sleep(pollPause) {
		s := w.runner.Status()
		if reached(&s) {
			return s
		}
		if time.Now().After(deadline) {
			w.t.Fatalf("never %s: %+v, listener %+v", what, s, s.Listener)
		}
	}
}

func (w *world) reaches(state string) runner.Status {
	w.t.Helper()
	return w.until(state, func(s *runner.Status) bool { return s.Recorder.State == state })
}

func (w *world) hears(state string) runner.Status {
	w.t.Helper()
	return w.until(state, func(s *runner.Status) bool { return s.Listener.State == state })
}

func (w *world) send(rec releases.Record) {
	w.t.Helper()
	raw, err := releases.Encode(signingKey, rec)
	w.must(err)
	w.add(raw)
}

func (w *world) add(raw string) {
	w.t.Helper()
	_, err := w.valkey.XAdd(releases.Stream, "*", []string{releases.FieldRec, raw})
	w.must(err)
}

// entries needs the ledger closed, which also proves that Stop let go of its lock.
func (w *world) entries(kind string) []model.Entry {
	w.t.Helper()
	l, err := ledger.Open(w.cfg.Dir, ledger.Options{})
	w.must(err)
	var found []model.Entry
	w.must(l.Scan(none, func(e model.Entry) error {
		if e.Type == kind {
			found = append(found, e)
		}
		return nil
	}))
	w.must(l.Close())
	return found
}

func write(seq uint64) releases.Record {
	return releases.Record{Producer: "p@1", Seq: seq, At: time.Now().UTC(), Kind: releases.KindWrite, Resource: "configmaps",
		Namespace: "shop", Write: &releases.Write{
			Name: "web", UID: "u1", Version: strconv.FormatUint(seq+one, base), Previous: strconv.FormatUint(seq, base),
		}}
}

func (w *world) ingest() {
	w.t.Helper()
	server := httptest.NewUnstartedServer(nil)
	server.StartTLS()
	pair := server.TLS.Certificates[none]
	server.Close()
	w.roots = x509.NewCertPool()
	w.roots.AddCert(server.Certificate())
	private, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	w.must(err)
	dir := w.t.TempDir()
	open, err := (&net.ListenConfig{}).Listen(w.t.Context(), "tcp", "127.0.0.1:0")
	w.must(err)
	w.must(open.Close())
	w.cfg.Audit = &audit.Config{
		Addr: open.Addr().String(), CertFile: filepath.Join(dir, "tls.crt"), KeyFile: filepath.Join(dir, "tls.key"),
		WebhookTokenFile: filepath.Join(dir, "webhook"), ImportTokenFile: filepath.Join(dir, "import"),
	}
	w.file(w.cfg.Audit.CertFile, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[none]})))
	w.file(w.cfg.Audit.KeyFile, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})))
	w.file(w.cfg.Audit.WebhookTokenFile, webhookToken)
	w.file(w.cfg.Audit.ImportTokenFile, importToken)
}

func (w *world) file(path, content string) {
	w.t.Helper()
	root, err := os.OpenRoot(filepath.Dir(path))
	w.must(err)
	w.must(root.WriteFile(filepath.Base(path), []byte(content), fileMode))
	w.must(root.Close())
}

func (w *world) post(body string) int {
	w.t.Helper()
	client := &http.Client{Timeout: waitLimit, Transport: &http.Transport{
		DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: w.roots, MinVersion: tls.VersionTLS12},
	}}
	req, err := http.NewRequestWithContext(w.t.Context(), http.MethodPost, "https://"+w.cfg.Audit.Addr+"/audit", strings.NewReader(body))
	w.must(err)
	req.Header.Set("Authorization", "Bearer "+webhookToken)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	w.must(err)
	w.must(res.Body.Close())
	return res.StatusCode
}
