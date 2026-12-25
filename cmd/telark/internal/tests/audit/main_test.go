package audit

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"github.com/telark/telark/internal/releases/ingest"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	namespace     = "telark"
	contextName   = "test"
	importer      = "audit-importer"
	importToken   = "import-token-value"
	webhookToken  = "webhook-token-value"
	listenerHost  = "audit.example.com"
	clusterIP     = "10.96.0.44"
	podName       = "exporter-0"
	tlsSecret     = "listener-tls"
	importSecret  = "telark-audit-import-token"
	webhookSecret = "telark-audit-webhook-token"
	component     = "app.kubernetes.io/component"
	exporter      = "exporter"
	auditCommand  = "audit"
	importCommand = "import"
	webhookConfig = "webhook-config"
	kubeFlag      = "--kubeconfig"
	createEvent   = `{"kind":"Event","apiVersion":"audit.k8s.io/v1","auditID":"write","verb":"create"}`
	readEvent     = `{"kind":"Event","apiVersion":"audit.k8s.io/v1","auditID":"read","verb":"get"}`
	cutEvent      = `{"kind":"Event","apiVersion":"audit.k8s.io/v1","auditID":"cut","annotations":{"audit.k8s.io/truncated":"true"},"verb":"create"}`
	noneCut       = " The API server had cut 0 events.\n"
	notDefault    = " (a custom app.name is not supported in this version): "
	lineEnd       = "\n"
	quote         = `"`
	whoAmI        = "POST selfsubjectreviews.authentication.k8s.io/"
	createVerb    = "create"
	updateVerb    = "update"
	getVerb       = "get"
	codeLabel     = "code"
	stdoutLabel   = "stdout"
	stderrLabel   = "stderr"
	acceptedLabel = "accepted"
	batchesLabel  = "batches"
	errorLabel    = "error"
	private       = 0o600
	none          = 0
	one           = 1
	two           = 2
	three         = 3
	lost          = -1
	garbled       = -2
	cut           = -3
)

// The validity spans the year 2000 too, where a synctest bubble's clock starts.
var (
	notBefore = time.Date(1999, time.January, 1, 0, 0, 0, 0, time.UTC)
	notAfter  = time.Date(2099, time.January, 1, 0, 0, 0, 0, time.UTC)
)

type authority struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
	pem         []byte
}

// listener stands in for the exporter's: Go lets no package under cmd/telark import the real one.
type listener struct {
	answers   []int
	reached   func()
	mutex     sync.Mutex
	batches   []string
	importers []string
}

func newAuthority(t *testing.T) *authority {
	t.Helper()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(one), Subject: pkix.Name{CommonName: "test CA"}, NotBefore: notBefore, NotAfter: notAfter,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	key := newKey(t)
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return &authority{certificate: certificate, key: key, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

func newKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (a *authority) issue(t *testing.T, names []string, addresses ...net.IP) tls.Certificate {
	t.Helper()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(two), NotBefore: notBefore, NotAfter: notAfter, DNSNames: names, IPAddresses: addresses,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	key := newKey(t)
	der, err := x509.CreateCertificate(rand.Reader, template, a.certificate, key.Public(), a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der, a.certificate.Raw}, PrivateKey: key}
}

func (a *authority) secret(served tls.Certificate) *corev1.Secret {
	chain := make([]byte, none, len(served.Certificate)*len(a.pem))
	for _, der := range served.Certificate {
		chain = append(chain, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	return secret(tlsSecret, map[string][]byte{"tls.crt": chain, "ca.crt": a.pem})
}

func secret(name string, data map[string][]byte) *corev1.Secret {
	return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: name}, Data: data}
}

func tokens() []runtime.Object {
	return []runtime.Object{
		secret(importSecret, map[string][]byte{"token": []byte(importToken + lineEnd)}),
		secret(webhookSecret, map[string][]byte{"token": []byte(webhookToken)}),
	}
}

func service() *corev1.Service {
	return &corev1.Service{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: "telark-exporter-audit"},
		Spec:       corev1.ServiceSpec{ClusterIP: clusterIP, Selector: map[string]string{component: exporter}},
	}
}

func pod(status corev1.ConditionStatus, volumes ...corev1.Volume) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Namespace: namespace, Name: podName, Labels: map[string]string{component: exporter}},
		Spec:       corev1.PodSpec{Volumes: volumes},
		Status:     corev1.PodStatus{Conditions: []corev1.PodCondition{{Type: corev1.PodReady, Status: status}}},
	}
}

func volume(name, secret string) corev1.Volume {
	return corev1.Volume{Name: name, VolumeSource: corev1.VolumeSource{Secret: &corev1.SecretVolumeSource{SecretName: secret}}}
}

func volumes() []corev1.Volume {
	return []corev1.Volume{
		volume(ingest.TLSVolume, tlsSecret), volume(ingest.WebhookVolume, webhookSecret), volume(ingest.ImportVolume, importSecret),
	}
}

func installed(certificate *corev1.Secret) []runtime.Object {
	return append(tokens(), service(), pod(corev1.ConditionTrue, volumes()...), certificate)
}

func (l *listener) serve(t *testing.T, served tls.Certificate) string {
	t.Helper()
	server := httptest.NewUnstartedServer(l)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{served}}
	server.Config.ErrorLog = log.New(io.Discard, "", none)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server.Listener.Addr().String()
}

func (l *listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == ingest.PathHealth {
		if l.reached != nil {
			l.reached()
			w.Header().Set("Connection", "close")
		}
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, ingest.MaxBodyBytes))
	switch {
	case r.Header.Get("Authorization") != "Bearer "+importToken:
		http.Error(w, "invalid token", http.StatusUnauthorized)
		return
	case r.Method+r.URL.Path != http.MethodPost+ingest.PathImport || r.Header.Get("Content-Type") != ingest.ContentTypeLines:
		http.Error(w, "wrong request", http.StatusBadRequest)
		return
	case err != nil:
		http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		return
	}
	switch status := l.keep(string(body), r.Header.Get(ingest.HeaderImporter)); status {
	case lost:
		panic(http.ErrAbortHandler)
	case cut:
		w.Header().Set("Content-Length", "2")
		_, _ = w.Write([]byte("{"))
		_ = http.NewResponseController(w).Flush()
		panic(http.ErrAbortHandler)
	case garbled:
		_, _ = w.Write([]byte("{"))
	case http.StatusOK:
		writes := bytes.Count(body, []byte(`"verb":"create"`))
		receipt := ingest.Receipt{Accepted: writes, Skipped: bytes.Count(body, []byte(lineEnd)) - writes}
		_ = json.NewEncoder(w).Encode(receipt)
	default:
		http.Error(w, "send the batch again", status)
	}
}

// keep records the batch and returns its scripted answer, 200 once the script ends.
func (l *listener) keep(body, name string) int {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	l.batches, l.importers = append(l.batches, body), append(l.importers, name)
	if len(l.answers) == none {
		return http.StatusOK
	}
	status := l.answers[none]
	l.answers = l.answers[one:]
	return status
}

func logFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "audit.log")
	if err := os.WriteFile(path, []byte(strings.Join(lines, lineEnd)), private); err != nil {
		t.Fatal(err)
	}
	return path
}

func run(t *testing.T, fake *testutil.FakeCluster, args ...string) testutil.Result {
	t.Helper()
	config := testutil.Kubeconfig(t, contextName, map[string]string{contextName: fake.URL})
	result := testutil.Run(t, append([]string{auditCommand, kubeFlag, config}, args...)...)
	if strings.Contains(result.Stdout+result.Stderr, importToken) || strings.Contains(result.Stderr, webhookToken) {
		t.Error("the output holds a token")
	}
	return result
}
