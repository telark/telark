package harness

import (
	"context"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	authenticationv1 "k8s.io/api/authentication/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/telark/telark/internal/releases"
)

const (
	// Label is on every container and network. "docker ps -aq --filter label=" with it finds what a killed test left.
	Label = "io.telark.test=releases"

	valkeyImage      = "docker.io/valkey/valkey:9.1.3"
	valkeyName       = "valkey"
	valkeyPort       = "6379"
	servicePort      = "8080"
	exporterService  = "telark-exporter-service"
	discoveryService = "telark-discovery-service"
	accountSuffix    = "-sa"
	signingSecret    = "telark-events-signing-key"
	redisConfig      = "telark-redis-cm"
	kubeAccountDir   = "/var/run/secrets/kubernetes.io/serviceaccount"
	serviceTokenDir  = "/var/run/secrets/telark.io/serviceaccount"
	serviceAudience  = "telark"
	tokenFile        = "token"
	readOnly         = ":ro"
	volume           = "--volume"
	testUser         = "harness"
	envTestPassword  = "HARNESS_PASSWORD"
	tokenSeconds     = 3600
	probeTimeout     = 2 * time.Second
	stopTimeout      = 60 * time.Second
	tailBytes        = 6000

	valkeyStart = `set -e
sh /scripts/init.sh
printf 'user %s on >%s ~* &* +@all\n' "$0" "$HARNESS_PASSWORD" >>/valkey-conf/users.acl
exec valkey-server /valkey-conf/valkey.conf "$@"`
)

func (e *Env) startNetwork() {
	e.t.Helper()
	e.network = "telark-test-" + strconv.Itoa(os.Getpid()) + "-" + freePort(e.t)
	e.guard()
	e.createNetwork()
	e.reachHost(docker(e.t, "network", "inspect", "--format", "{{(index .IPAM.Config 0).Gateway}}", e.network))
}

func (e *Env) createNetwork() {
	e.t.Helper()
	docker(e.t, "network", "create", "--label", Label, e.network)
	e.t.Cleanup(func() { remove(e.t, "network", "rm", e.network) })
}

// The chart's own init script writes the config and the users. The test's user is added after them, and the two options
// keep the disk file searchable: a compressed string would hide a leak.
func (e *Env) Valkey() *Valkey {
	e.t.Helper()
	port := freePort(e.t)
	client := redis.NewClient(&redis.Options{Addr: net.JoinHostPort(loopback, port), Username: testUser, Password: e.password})
	e.t.Cleanup(func() { _ = client.Close() })
	disk := e.mkdir("valkey")
	v := &Valkey{Client: client, Disk: disk, Container: e.create(valkeyName,
		func(t testing.TB) bool { return client.Ping(t.Context()).Err() == nil },
		[]string{"--network-alias", e.files[redisConfig]["REDIS_HOST"], "--publish", publish(port, valkeyPort), volume, disk + ":/data",
			volume, e.mkdir("valkey-conf") + ":/valkey-conf", volume, e.mounted(valkeyScripts) + ":/scripts" + readOnly,
			volume, e.mounted(valkeyConfig) + ":/usr/local/etc/valkey" + readOnly,
			volume, e.mounted(valkeyUsers) + ":/valkey-users-secret" + readOnly,
			"--env", envTestPassword + "=" + e.password, "--entrypoint", "sh", valkeyImage},
		"-c", valkeyStart, testUser, "--aof-use-rdb-preamble", "no", "--rdbcompression", "no")}
	e.t.Cleanup(func() {
		if v.running(e.t) {
			v.checkRefused(e.t)
		}
	})
	return v
}

// Stop checks first, since Valkey forgets what it denied.
func (v *Valkey) Stop(t testing.TB, signal string) {
	t.Helper()
	v.checkRefused(t)
	v.Container.Stop(t, signal)
}

// Exporter without releases only serves its API, so the stream stays as discovery wrote it.
func (e *Env) Exporter(records bool) *Exporter {
	e.t.Helper()
	x := &Exporter{Ledger: e.mkdir("ledger"), Snapshots: e.mkdir("snapshots"), Reports: e.mkdir("reports")}
	x.Container = e.service("exporter", exporterService, map[string]string{"RELEASES_ENABLED": strconv.FormatBool(records)},
		append(e.auditOptions(), volume, x.Ledger+":/ledger", volume, x.Snapshots+":/snapshots", volume, x.Reports+":/reports")...)
	return x
}

func (x *Exporter) Start(t testing.TB) {
	t.Helper()
	x.Container.Start(t)
	if last := len(x.downs) - one; last >= none {
		x.downs[last].To = time.Now()
	}
}

func (x *Exporter) Stop(t testing.TB, signal string) {
	t.Helper()
	x.downs = append(x.downs, Downtime{From: time.Now()})
	x.Container.Stop(t, signal)
}

func (e *Env) Discovery() *Container {
	e.t.Helper()
	return e.service("discovery", discoveryService, nil)
}

// service runs the Linux binary as the chart's pod would: with its variables, Secrets and account.
func (e *Env) service(name, service string, changed map[string]string, options ...string) *Container {
	e.t.Helper()
	account, port := service+accountSuffix, freePort(e.t)
	kube := filepath.Dir(e.write(service+"/kube/"+tokenFile, e.token(account)))
	e.write(service+"/kube/ca.crt", e.ca)
	e.write(service+"/kube/namespace", []byte(Namespace))
	peer := filepath.Dir(e.write(service+"/peer/"+tokenFile, e.token(account, serviceAudience)))
	options = append(options, "--add-host", e.hostEntry, "--read-only", "--entrypoint", "/telark",
		"--publish", publish(port, servicePort), volume, e.build(name)+":/telark"+readOnly,
		volume, kube+":"+kubeAccountDir+readOnly, volume, peer+":"+serviceTokenDir+readOnly)
	env := e.variables(service)
	env["KUBERNETES_SERVICE_HOST"], env["KUBERNETES_SERVICE_PORT"] = serverName, e.port
	maps.Copy(env, changed)
	for key, value := range env {
		options = append(options, "--env", key+"="+value)
	}
	for dir, secret := range e.secrets(service) {
		options = append(options, volume, e.sync(e.t, secret)+":"+dir+readOnly)
	}
	url := "http://" + net.JoinHostPort(loopback, port) + "/api/v1/status/ready"
	return e.create(service, func(t testing.TB) bool { return answers(t, url) }, append(options, valkeyImage))
}

func (e *Env) build(name string) string {
	e.t.Helper()
	path := filepath.Join(e.binaries, name)
	if _, err := os.Stat(path); err == nil {
		return path
	}
	build := command(e.t.Context(), "go", "build", "-o", path, "github.com/telark/telark/services/"+name)
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux",
		"GOARCH="+docker(e.t, "version", "--format", "{{.Server.Arch}}"))
	building.Lock()
	defer building.Unlock()
	if out, err := build.CombinedOutput(); err != nil {
		e.t.Fatalf("build %s: %v\n%s", name, err, out)
	}
	return path
}

func (e *Env) token(account string, audiences ...string) []byte {
	e.t.Helper()
	seconds := int64(tokenSeconds)
	request := &authenticationv1.TokenRequest{
		Spec: authenticationv1.TokenRequestSpec{Audiences: audiences, ExpirationSeconds: &seconds},
	}
	accounts := e.Kube.CoreV1().ServiceAccounts(Namespace)
	granted := must(accounts.CreateToken(e.t.Context(), account, request, metav1.CreateOptions{}))(e.t)
	return []byte(granted.Status.Token)
}

func (e *Env) create(host string, ready func(testing.TB) bool, options []string, args ...string) *Container {
	e.t.Helper()
	c := &Container{name: e.network + "-" + host, ready: ready}
	user := strconv.Itoa(os.Getuid()) + ":" + strconv.Itoa(os.Getgid())
	docker(e.t, slices.Concat([]string{
		"create", "--name", c.name, "--label", Label, "--network", e.network, "--network-alias", host, "--hostname", host, "--user", user,
	}, options, args)...)
	e.t.Cleanup(func() {
		defer remove(e.t, "rm", "--force", "--volumes", c.name)
		if e.t.Failed() {
			e.t.Logf("%s:\n%s", host, tail(c.Logs(e.t)))
		}
	})
	return c
}

func (c *Container) Start(t testing.TB) {
	t.Helper()
	docker(t, "start", c.name)
	Wait(t, c.name+" to be ready", func() bool {
		if !c.running(t) {
			t.Fatalf("%s stopped before it was ready", c.name)
		}
		return c.ready(t)
	})
}

func (c *Container) running(t testing.TB) bool {
	t.Helper()
	return docker(t, "inspect", "--format", "{{.State.Running}}", c.name) == "true"
}

// Stop sends TERM or KILL and waits until the process is gone.
func (c *Container) Stop(t testing.TB, signal string) {
	t.Helper()
	docker(t, "kill", "--signal", signal, c.name)
	docker(t, "wait", c.name)
}

// Logs holds every run of the container, not only the last.
func (c *Container) Logs(t testing.TB) []byte {
	t.Helper()
	return []byte(docker(t, "logs", c.name))
}

// Say writes to the log of the running container, as its own process does.
func (c *Container) Say(t testing.TB, text string) {
	t.Helper()
	docker(t, "exec", c.name, "sh", "-c", `printf '%s\n' "$0" >/proc/1/fd/1`, text)
}

func (v *Valkey) SaveDisk(t testing.TB) string {
	t.Helper()
	saved := filepath.Join(t.TempDir(), valkeyName)
	copyDir(t, saved, v.Disk)
	return saved
}

// RestoreDisk needs a stopped Valkey, which would write over the file otherwise. The mounted directory itself stays.
func (v *Valkey) RestoreDisk(t testing.TB, saved string) {
	t.Helper()
	for _, entry := range must(os.ReadDir(v.Disk))(t) {
		if err := os.RemoveAll(filepath.Join(v.Disk, entry.Name())); err != nil {
			t.Fatal(err)
		}
	}
	copyDir(t, v.Disk, saved)
}

func copyDir(t testing.TB, to, from string) {
	t.Helper()
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
}

func (v *Valkey) Entries(t testing.TB) []redis.XMessage {
	t.Helper()
	return must(v.Client.XRange(t.Context(), releases.Stream, "-", "+").Result())(t)
}

func publish(host, inside string) string { return net.JoinHostPort(loopback, host) + ":" + inside }

func answers(t testing.TB, url string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), probeTimeout)
	defer cancel()
	response, err := http.DefaultClient.Do(must(http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody))(t))
	if err != nil {
		return false
	}
	_ = response.Body.Close()
	return response.StatusCode == http.StatusOK
}

// A cleanup runs after the test's own context ended.
func docker(t testing.TB, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), stopTimeout)
	defer cancel()
	out, err := command(ctx, "docker", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", args[0], err, tail(out))
	}
	return strings.TrimSpace(string(out))
}

func remove(t testing.TB, args ...string) {
	t.Helper()
	if out, err := command(context.WithoutCancel(t.Context()), "docker", args...).CombinedOutput(); err != nil {
		t.Errorf("docker %s: %v\n%s", args[0], err, out)
	}
}

func tail(text []byte) []byte { return text[max(len(text)-tailBytes, none):] }
