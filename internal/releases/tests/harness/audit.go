package harness

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases/ingest"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	auditv1 "k8s.io/apiserver/pkg/apis/audit/v1"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
	"sigs.k8s.io/yaml"
)

const (
	certificateSecret = "audit-listener"
	auditPort         = "8444"
	certificateLife   = 24 * time.Hour
	webhookFile       = "--audit-webhook-config-file="
	flagLine          = "#   " // The command indents the flags, and nothing else.
	policyFile        = "--audit-policy-file="
	node              = "harness"
	spdy              = "SPDY/3.1"
	execProtocol      = "v4.channel.k8s.io"
	upgrade           = "Upgrade"
)

// createCertificate makes what the user has to: the chart only names the Secret of the listener's certificate.
func (e *Env) createCertificate() {
	e.t.Helper()
	e.auditPort = freePort(e.t)
	key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))(e.t)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(one), Subject: pkix.Name{CommonName: "audit"}, IPAddresses: []net.IP{net.ParseIP(loopback)},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(certificateLife), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	raw := must(x509.CreateCertificate(rand.Reader, template, template, key.Public(), key))(e.t)
	certificate := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}))
	private := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: must(x509.MarshalPKCS8PrivateKey(key))(e.t)})
	secret := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: certificateSecret}, StringData: map[string]string{
		"tls.crt": certificate, "ca.crt": certificate, "tls.key": string(private),
	}}
	must(e.Kube.CoreV1().Secrets(Namespace).Create(e.t.Context(), secret, metav1.CreateOptions{}))(e.t)
}

// auditOptions publish the listener where the API server looks for it.
func (e *Env) auditOptions() []string {
	if e.auditPort == "" {
		return nil
	}
	return []string{"--publish", publish(e.auditPort, auditPort)}
}

// connectAudit does what the output of "telark audit webhook-config" says: it adds the rules to the policy, saves the
// webhook's config and starts the API server again with the flags.
func (e *Env) connectAudit() {
	e.t.Helper()
	// The command finds the Secrets through the exporter's pod, which nothing here would create.
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: exporterService, Labels: e.labels[exporterService]}, Spec: *e.pods[exporterService]}
	must(e.Kube.CoreV1().Pods(Namespace).Create(e.t.Context(), pod, metav1.CreateOptions{}))(e.t)

	policyText, config, found := strings.Cut(e.webhookConfig(), "\n---\n")
	var flags []string
	for line := range strings.Lines(config) {
		if flag, found := strings.CutPrefix(strings.TrimSpace(line), flagLine); found {
			if strings.HasPrefix(flag, webhookFile) {
				flag = webhookFile + e.write("apiserver/webhook.yaml", []byte(config))
			}
			flags = append(flags, flag)
		}
	}
	if !found || len(flags) == none {
		e.t.Fatalf("telark audit webhook-config prints no flags:\n%s", config)
	}
	var own, telark auditv1.Policy
	check(e.t, yaml.Unmarshal([]byte(auditPolicy), &own))
	check(e.t, yaml.Unmarshal([]byte(policyText), &telark))
	// The last rule of the harness drops the rest, and the rule before it holds only requests of Telark itself.
	telark.Rules = append(own.Rules[:one:one], telark.Rules...)
	e.server(append(flags, policyFile+e.write("apiserver/merged.json", must(yaml.Marshal(telark))(e.t)))...)
}

func (e *Env) webhookConfig() string {
	e.t.Helper()
	config := clientcmdapi.NewConfig()
	config.Clusters[node] = &clientcmdapi.Cluster{Server: e.config.Host, TLSServerName: serverName, CertificateAuthorityData: e.ca}
	config.AuthInfos[node] = &clientcmdapi.AuthInfo{Token: e.config.BearerToken}
	config.Contexts[node], config.CurrentContext = &clientcmdapi.Context{Cluster: node, AuthInfo: node}, node
	file, binary := e.write("kubeconfig", must(clientcmd.Write(*config))(e.t)), filepath.Join(e.binaries, "telark-cli")
	if out, err := command(e.t.Context(), "go", "build", "-o", binary, "github.com/telark/telark/cmd/telark").CombinedOutput(); err != nil {
		e.t.Fatalf("build the telark command: %v\n%s", err, out)
	}
	run := command(e.t.Context(), binary, "audit", "webhook-config", "--kubeconfig", file, "--namespace", Namespace,
		"--address", net.JoinHostPort(loopback, e.auditPort))
	var refused strings.Builder
	run.Stderr = &refused
	out, err := run.Output()
	if err != nil {
		e.t.Fatalf("telark audit webhook-config: %v\n%s", err, refused.String())
	}
	return string(out)
}

// CreatePod makes a pod whose sessions open: its node is a listener here that accepts each one.
func (e *Env) CreatePod(namespace, name string) {
	e.t.Helper()
	kubelet := httptest.NewTLSServer(http.HandlerFunc(serveSession))
	e.t.Cleanup(kubelet.Close)
	address := must(url.Parse(kubelet.URL))(e.t)
	ctx, core := e.t.Context(), e.Kube.CoreV1()
	host := must(core.Nodes().Create(ctx, &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: node}}, metav1.CreateOptions{}))(e.t)
	host.Status.Addresses = []corev1.NodeAddress{{Type: corev1.NodeInternalIP, Address: address.Hostname()}}
	must(fmt.Sscan(address.Port(), &host.Status.DaemonEndpoints.KubeletEndpoint.Port))(e.t)
	must(core.Nodes().UpdateStatus(ctx, host, metav1.UpdateOptions{}))(e.t)
	account := &corev1.ServiceAccount{ObjectMeta: metav1.ObjectMeta{Name: "default"}}
	must(core.ServiceAccounts(namespace).Create(ctx, account, metav1.CreateOptions{}))(e.t)
	must(core.Pods(namespace).Create(ctx, &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: corev1.PodSpec{
		NodeName: node, Containers: []corev1.Container{{Name: name, Image: name}},
	}}, metav1.CreateOptions{}))(e.t)
}

// PostAudit sends a body to the exporter's listener as the API server would, with its token.
func (e *Env) PostAudit(t testing.TB, body string) (status int, answer []byte) {
	t.Helper()
	var token string
	for _, v := range e.pods[exporterService].Volumes {
		if v.Name == ingest.WebhookVolume {
			token = e.files[v.Secret.SecretName][ingest.TokenKey]
		}
	}
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(must(e.Kube.CoreV1().Secrets(Namespace).Get(t.Context(), certificateSecret, metav1.GetOptions{}))(t).Data["ca.crt"])
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}
	defer transport.CloseIdleConnections()
	path := "https://" + net.JoinHostPort(loopback, e.auditPort) + ingest.PathWebhook
	request := must(http.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(body)))(t)
	request.Header = http.Header{"Authorization": {"Bearer " + token}, "Content-Type": {ingest.ContentTypeJSON}}
	response, err := (&http.Client{Transport: transport, Timeout: stopTimeout}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	return response.StatusCode, must(io.ReadAll(response.Body))(t)
}

func serveSession(w http.ResponseWriter, _ *http.Request) {
	connection, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return
	}
	defer func() { _ = connection.Close() }()
	_, _ = io.WriteString(connection, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: "+spdy+
		"\r\nX-Stream-Protocol-Version: "+execProtocol+"\r\n\r\n")
	_, _ = io.Copy(io.Discard, connection)
}

// Exec opens a session in the pod as the writer, and closes it.
func (e *Env) Exec(t testing.TB, namespace, pod, run string) {
	t.Helper()
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(e.ca)
	dialer := &tls.Dialer{Config: &tls.Config{RootCAs: roots, ServerName: serverName, MinVersion: tls.VersionTLS12}}
	ctx, cancel := context.WithTimeout(t.Context(), stopTimeout)
	defer cancel()
	connection := must(dialer.DialContext(ctx, "tcp", net.JoinHostPort(e.address, e.port)))(t)
	defer func() { _ = connection.Close() }()
	query := url.Values{"command": {run}, "container": {pod}, "stdout": {"true"}}
	path := e.config.Host + "/api/v1/namespaces/" + namespace + "/pods/" + pod + "/exec?" + query.Encode()
	request := must(http.NewRequestWithContext(ctx, http.MethodPost, path, http.NoBody))(t)
	request.Header = http.Header{
		"Authorization": {"Bearer " + e.writerToken}, "Connection": {upgrade}, upgrade: {spdy}, "X-Stream-Protocol-Version": {execProtocol},
	}
	check(t, request.Write(connection))
	response, err := http.ReadResponse(bufio.NewReader(connection), request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusSwitchingProtocols {
		text, _ := io.ReadAll(response.Body)
		t.Fatalf("exec in %s: %s %s", pod, response.Status, text)
	}
}
