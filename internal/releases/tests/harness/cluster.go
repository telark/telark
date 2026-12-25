package harness

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"io/fs"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextensions "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/yaml"
)

const (
	Namespace = "telark"

	envAssets = "KUBEBUILDER_ASSETS"
	// envRequired is set by the CI job that runs this package: there a missing API server is a failure.
	envRequired = "TELARK_HARNESS_REQUIRED"
	serverName  = "kubernetes.default.svc"
	// WriterName is the user of Env.Writer, AdminName the one of Env.Kube and Env.Dynamic.
	WriterName = "writer"
	AdminName  = "harness"
	loopback   = "127.0.0.1"
	private    = 0o600
	directory  = 0o700
	patience   = 90 * time.Second
	pause      = 100 * time.Millisecond

	// APIServerVersion is the chart's oldest supported Kubernetes, also the version setup-envtest downloads.
	APIServerVersion = "1.34.1"

	// No system hands these ports to a client or to a listener on port 0, and they are not node ports.
	firstPort = 20000
	portStart = 9000
	portStep  = 1
	decimal   = 10
)

// A stopped test process can't clean up, so the end of its pipe does. A line on the pipe means that it did.
const guardScript = `trap "" INT TERM HUP
read -r _ && exit
for file in "$1"/*.pid; do [ -f "$file" ] && kill -9 "$(cat "$file")"; done
docker ps -aq --filter "name=$2" | xargs docker rm --force --volumes
docker network ls -q --filter "name=$2" | xargs docker network rm
rm -rf "$(dirname "$1")"`

var (
	lastPort atomic.Int64
	// Two API servers at once are enough for a laptop. The audited one takes longest, so it never waits for the others.
	plainServer, auditedServer = make(chan struct{}, one), make(chan struct{}, one)
	// Two builds at once would each compile the same packages while Go's build cache is empty.
	building sync.Mutex
)

// Start skips the test without the API server's binaries, unless envRequired is set. With them, everything else must work.
func Start(t testing.TB) *Env {
	t.Helper()
	return launch(t, false, plainServer)
}

// StartAudited also sends the API server's audit events to the exporter, set up with what the telark command prints.
func StartAudited(t testing.TB) *Env {
	t.Helper()
	return launch(t, true, auditedServer)
}

// StartAuditedInTurn is for a short test: it takes turns with the plain servers, not with the long audited one.
func StartAuditedInTurn(t testing.TB) *Env {
	t.Helper()
	return launch(t, true, plainServer)
}

func launch(t testing.TB, audited bool, slot chan struct{}) *Env {
	t.Helper()
	assets := os.Getenv(envAssets)
	if assets == "" && os.Getenv(envRequired) != "" {
		t.Fatalf("%s is not set: with %s set this test must run, see docs/testing/README.md", envAssets, envRequired)
	}
	if assets == "" {
		t.Skipf("%s is not set: this test needs a real API server (setup-envtest) and Docker, see docs/testing/README.md", envAssets)
	}
	slot <- struct{}{}
	t.Cleanup(func() { <-slot })
	e := &Env{t: t, dir: t.TempDir(), password: rand.Text(),
		files: map[string]map[string]string{}, pods: map[string]*corev1.PodSpec{}, labels: map[string]map[string]string{},
		Keys: Keys{Value: releases.NewKey(), Hash: releases.NewKey()}}
	e.binaries = e.mkdir("bin")
	e.startNetwork()
	e.startAPIServer(assets)
	e.installCRDs()
	e.CreateNamespace(Namespace)
	if audited {
		e.createCertificate()
	}
	e.setUp(nil)
	if audited {
		e.connectAudit()
	}
	e.t.Cleanup(e.checkForbidden)
	return e
}

func (e *Env) startAPIServer(assets string) {
	e.t.Helper()
	etcd := "http://" + net.JoinHostPort(loopback, freePort(e.t))
	store := e.daemon(filepath.Join(assets, "etcd"),
		"--data-dir="+e.mkdir("etcd"), "--listen-client-urls="+etcd, "--advertise-client-urls="+etcd,
		"--listen-peer-urls=http://"+net.JoinHostPort(loopback, "0"), "--unsafe-no-fsync")
	e.await("etcd", store.stopped, func() bool { return answers(e.t, etcd+"/health") })

	certs, admin, writer := e.mkdir("apiserver"), rand.Text(), rand.Text()
	e.port = freePort(e.t)
	accountKey := e.write("apiserver/accounts.key", signingKey(e.t))
	policy := e.write("apiserver/policy.json", []byte(auditPolicy))
	e.audit = filepath.Join(certs, "audit.log")
	tokens := e.write("apiserver/tokens.csv", []byte(login(admin, AdminName)+login(writer, WriterName)))
	args := []string{
		"--etcd-servers=" + etcd, "--cert-dir=" + certs, "--bind-address=" + e.address, "--advertise-address=" + e.address,
		"--secure-port=" + e.port, "--token-auth-file=" + tokens, "--authorization-mode=Node,RBAC", "--anonymous-auth=false",
		"--audit-policy-file=" + policy, "--audit-log-path=" + e.audit,
		"--service-account-key-file=" + accountKey, "--service-account-signing-key-file=" + accountKey,
		"--service-account-issuer=https://" + serverName, "--service-cluster-ip-range=10.0.0.0/24",
	}
	var api process
	e.server = func(more ...string) {
		if api.Process != nil {
			_ = api.Kill()
			<-api.stopped
		}
		api = e.daemon(filepath.Join(assets, "kube-apiserver"), slices.Concat(args, more)...)
	}
	e.server()

	// The file is there before its content is.
	e.await("the API server's certificate", api.stopped, func() bool {
		var err error
		e.ca, err = fs.ReadFile(os.DirFS(certs), "apiserver.crt")
		return err == nil && x509.NewCertPool().AppendCertsFromPEM(e.ca)
	})
	e.config = &rest.Config{
		Host: "https://" + net.JoinHostPort(e.address, e.port), BearerToken: admin,
		TLSClientConfig: rest.TLSClientConfig{ServerName: serverName, CAData: e.ca},
	}
	e.Kube, e.Dynamic = must(kubernetes.NewForConfig(e.config))(e.t), must(dynamic.NewForConfig(e.config))(e.t)
	other := rest.CopyConfig(e.config)
	other.BearerToken, e.writerToken = writer, writer
	e.Writer = must(kubernetes.NewForConfig(other))(e.t)
	e.Users = map[string]dynamic.Interface{AdminName: e.Dynamic, WriterName: must(dynamic.NewForConfig(other))(e.t)}
	e.ready(api.stopped)
	start := e.server
	e.server = func(more ...string) {
		start(more...)
		e.ready(api.stopped)
	}
	if got := must(e.Kube.Discovery().ServerVersion())(e.t).GitVersion; got != "v"+APIServerVersion {
		e.t.Fatalf("%s holds Kubernetes %s, want v%s", envAssets, got, APIServerVersion)
	}
}

func login(token, name string) string { return token + "," + name + "," + name + ",system:masters\n" }

func (e *Env) ready(stopped <-chan struct{}) {
	e.t.Helper()
	var answer []byte
	var refused error
	e.t.Cleanup(func() {
		if refused != nil {
			e.t.Logf("last answer of the API server: %v\n%s", refused, answer)
		}
	})
	e.await("the API server", stopped, func() bool {
		answer, refused = e.Kube.Discovery().RESTClient().Get().AbsPath("/readyz").Timeout(probeTimeout).Do(e.t.Context()).Raw()
		return refused == nil
	})
}

func (e *Env) installCRDs() {
	e.t.Helper()
	client := must(apiextensions.NewForConfig(e.config))(e.t).ApiextensionsV1().CustomResourceDefinitions()
	var names []string
	for file, text := range e.render(crdChart, map[string]any{}) {
		crd := apiextensionsv1.CustomResourceDefinition{}
		if filepath.Ext(file) != ".yaml" || strings.TrimSpace(text) == "" {
			continue
		}
		if err := yaml.Unmarshal([]byte(text), &crd); err != nil {
			e.t.Fatalf("read %s: %v", file, err)
		}
		must(client.Create(e.t.Context(), &crd, metav1.CreateOptions{}))(e.t)
		names = append(names, crd.Name)
	}
	for _, name := range names {
		Wait(e.t, name, func() bool {
			crd, err := client.Get(e.t.Context(), name, metav1.GetOptions{})
			return err == nil && established(crd)
		})
	}
}

func established(crd *apiextensionsv1.CustomResourceDefinition) bool {
	for _, condition := range crd.Status.Conditions {
		if condition.Type == apiextensionsv1.Established {
			return condition.Status == apiextensionsv1.ConditionTrue
		}
	}
	return false
}

// Install adds a second release of the chart for the same API server, with a network, Valkey and keys of its own. The keys
// are in the Secrets the chart's existingSecret values name.
func (e *Env) Install(valueSecret, hashSecret string) *Env {
	e.t.Helper()
	next := *e
	next.dir, next.password, next.Keys = e.mkdir("second"), rand.Text(), Keys{Value: releases.NewKey(), Hash: releases.NewKey()}
	next.auditPort = ""
	next.files, next.pods = map[string]map[string]string{}, map[string]*corev1.PodSpec{}
	next.network = e.network + "-second"
	next.createNetwork()
	next.setUp(map[string]any{
		"value":       map[string]any{"existingSecret": valueSecret},
		"fingerprint": map[string]any{"existingSecret": hashSecret},
	})
	return &next
}

// setUp fills the key Secrets the pods mount, as an earlier start or the user did.
func (e *Env) setUp(keys map[string]any) {
	e.t.Helper()
	e.installChart(releasesOn(keys, e.auditPort != ""))
	e.Keys.Signing = e.files[signingSecret]["key"]
	e.ValueSecret, e.HashSecret = e.mountedSecret(releases.ValueKeyDir), e.mountedSecret(releases.HashKeyDir)
	e.SetSecret(e.t, e.ValueSecret, map[string]string{releases.KeyFileCurrent: e.Keys.Value})
	e.SetSecret(e.t, e.HashSecret, map[string]string{releases.KeyFileCurrent: e.Keys.Hash})
}

func (e *Env) CreateNamespace(name string) {
	e.t.Helper()
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: name}}
	must(e.Kube.CoreV1().Namespaces().Create(e.t.Context(), namespace, metav1.CreateOptions{}))(e.t)
}

// daemon runs on the host until the test ends. The channel closes when the process does.
func (e *Env) daemon(binary string, args ...string) process {
	e.t.Helper()
	path := filepath.Join(e.dir, filepath.Base(binary)+".log")
	log, stopped := must(os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_APPEND|os.O_WRONLY, private))(e.t), make(chan struct{})
	command := command(context.WithoutCancel(e.t.Context()), binary, args...)
	command.Stdout, command.Stderr = log, log
	if err := command.Start(); err != nil {
		e.t.Fatalf("start %s: %v", binary, err)
	}
	go func() {
		_ = command.Wait()
		close(stopped)
	}()
	e.t.Cleanup(func() {
		_ = command.Process.Kill()
		<-stopped
		_ = log.Close()
		if e.t.Failed() {
			e.t.Logf("%s:\n%s", filepath.Base(binary), tail(must(os.ReadFile(log.Name()))(e.t)))
		}
	})
	e.write(filepath.Base(binary)+".pid", []byte(strconv.Itoa(command.Process.Pid)))
	return process{Process: command.Process, stopped: stopped}
}

func (e *Env) await(what string, stopped <-chan struct{}, done func() bool) {
	e.t.Helper()
	Wait(e.t, what, func() bool {
		select {
		case <-stopped:
			e.t.Fatalf("the process stopped before %s was ready", what)
		default:
		}
		return done()
	})
}

func (e *Env) guard() {
	e.t.Helper()
	guard := command(context.WithoutCancel(e.t.Context()), "sh", "-c", guardScript, "guard", e.dir, e.network)
	pipe := must(guard.StdinPipe())(e.t)
	if err := guard.Start(); err != nil {
		e.t.Fatalf("start the guard: %v", err)
	}
	e.t.Cleanup(func() {
		_, _ = pipe.Write([]byte("done\n"))
		_ = guard.Wait()
	})
}

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}

func (e *Env) mkdir(name string) string {
	e.t.Helper()
	path := filepath.Join(e.dir, name)
	if err := os.MkdirAll(path, directory); err != nil {
		e.t.Fatal(err)
	}
	return path
}

func (e *Env) write(name string, data []byte) string {
	e.t.Helper()
	path := filepath.Join(e.mkdir(filepath.Dir(name)), filepath.Base(name))
	if err := os.WriteFile(path, data, private); err != nil {
		e.t.Fatal(err)
	}
	return path
}

// On Linux the host itself has the network's gateway address. Docker Desktop forwards to the host's loopback instead.
func (e *Env) reachHost(gateway string) {
	e.address, e.hostEntry = loopback, serverName+":host-gateway"
	if runtime.GOOS == "linux" {
		if net.ParseIP(gateway) == nil {
			e.t.Fatalf("the test network has the gateway %q, want an address", gateway)
		}
		e.address, e.hostEntry = gateway, serverName+":"+gateway
	}
}

func signingKey(t testing.TB) []byte {
	t.Helper()
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))(t)
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: must(x509.MarshalECPrivateKey(key))(t)})
}

func freePort(t testing.TB) string {
	t.Helper()
	lastPort.CompareAndSwap(none, firstPort+must(rand.Int(rand.Reader, big.NewInt(portStart)))(t).Int64())
	for {
		port := strconv.FormatInt(lastPort.Add(portStep), decimal)
		if listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", net.JoinHostPort(loopback, port)); err == nil {
			_ = listener.Close()
			return port
		}
	}
}

func Wait(t testing.TB, what string, done func() bool) {
	t.Helper()
	WaitUpTo(t, patience, what, done)
}

func WaitUpTo(t testing.TB, limit time.Duration, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(limit); !done(); time.Sleep(pause) {
		if time.Now().After(end) {
			t.Fatalf("waited %s for %s", limit, what)
		}
	}
}

func must[T any](value T, err error) func(testing.TB) T {
	return func(t testing.TB) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}
