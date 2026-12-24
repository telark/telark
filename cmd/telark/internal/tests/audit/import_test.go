package audit

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/root"
	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

func TestImportSendsTheEventsOfAFile(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, []string{listenerHost})
	target := &listener{}
	fake := testutil.StartCluster(t, testutil.Cluster{
		User: importer, Listener: target.serve(t, served), Objects: installed(ca.secret(served)),
	})
	result := run(t, fake, importCommand, logFile(t, createEvent, "", readEvent, createEvent))
	testutil.Equal(t, stderrLabel, result.Stderr, "")
	testutil.Equal(t, codeLabel, result.Code, none)
	testutil.Equal(t, stdoutLabel, result.Stdout, "Accepted 2 events, skipped 1 that record no change, refused 0 lines."+noneCut)
	testutil.Equal(t, batchesLabel, strings.Join(target.batches, ""), createEvent+lineEnd+readEvent+lineEnd+createEvent+lineEnd)
	testutil.Equal(t, "importer", strings.Join(target.importers, "|"), importer)
}

func TestImportSendsCutEventsAndCountsThem(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, []string{listenerHost})
	target := &listener{}
	fake := testutil.StartCluster(t, testutil.Cluster{Listener: target.serve(t, served), Objects: installed(ca.secret(served))})
	result := run(t, fake, importCommand, logFile(t, cutEvent, createEvent, cutEvent))
	testutil.Equal(t, codeLabel, result.Code, none)
	testutil.Equal(t, stdoutLabel, result.Stdout, "Accepted 3 events, skipped 0 that record no change, refused 0 lines. "+
		"The API server had cut 2 events.\nA cut event was over the API server's size limit and has no body: it proves an author "+
		"only through the annotations of Telark's admission policy, otherwise the author is approximate.\n")
	testutil.Equal(t, batchesLabel, strings.Join(target.batches, ""), cutEvent+lineEnd+createEvent+lineEnd+cutEvent+lineEnd)
}

func TestARefusedLineDoesNotStopTheImport(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, nil, []byte{10, 96, 0, 44})
	target := &listener{}
	fake := testutil.StartCluster(t, testutil.Cluster{Listener: target.serve(t, served), Objects: installed(ca.secret(served))})
	path := logFile(t, createEvent, "SECRET-BODY", `{"kind":"Event"}`, createEvent)
	result := run(t, fake, importCommand, path)
	testutil.Equal(t, codeLabel, result.Code, one)
	testutil.Equal(t, stdoutLabel, result.Stdout, "Accepted 2 events, skipped 0 that record no change, refused 2 lines."+noneCut)
	testutil.Equal(t, stderrLabel, result.Stderr,
		"Error: 2 lines of "+path+" are not audit.k8s.io/v1 events and were not imported, the first is line 2\n")
}

func TestARefusedBatchStopsTheImport(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, []string{listenerHost})
	target := &listener{answers: []int{http.StatusRequestEntityTooLarge}}
	fake := testutil.StartCluster(t, testutil.Cluster{Listener: target.serve(t, served), Objects: installed(ca.secret(served))})
	result := run(t, fake, importCommand, logFile(t, createEvent))
	testutil.Equal(t, codeLabel, result.Code, one)
	testutil.Equal(t, stdoutLabel, result.Stdout, "Accepted 0 events, skipped 0 that record no change, refused 0 lines."+noneCut)
	testutil.Equal(t, stderrLabel, result.Stderr, "Error: the import stopped before the end, run it again to finish it: "+
		"the audit listener answered 413 Request Entity Too Large: send the batch again\n")
	testutil.Equal(t, batchesLabel, len(target.batches), one)
}

type refusal struct {
	objects []runtime.Object
	refuse  string
	want    string
}

func checkRefusal(t *testing.T, served tls.Certificate, test refusal) {
	t.Helper()
	target := &listener{}
	fake := testutil.StartCluster(t, testutil.Cluster{Listener: target.serve(t, served), Objects: test.objects})
	if test.refuse != "" {
		fake.Refuse(test.refuse, http.StatusForbidden)
	}
	result := run(t, fake, importCommand, logFile(t, createEvent))
	testutil.Equal(t, codeLabel, result.Code, one)
	testutil.Equal(t, stdoutLabel, result.Stdout, "")
	testutil.Contains(t, stderrLabel, result.Stderr, test.want)
	testutil.Equal(t, batchesLabel, len(target.batches), none)
}

func TestImportNeedsTheListener(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, []string{listenerHost})
	good, unnamed := ca.secret(served), ca.secret(ca.issue(t, nil))
	noCA, noLeaf := ca.secret(served), ca.secret(served)
	delete(noCA.Data, "ca.crt")
	delete(noLeaf.Data, "tls.crt")
	ready := pod(corev1.ConditionTrue, volumes()...)
	open := service()
	open.Spec.Selector = nil
	cases := map[string]refusal{
		"no selector":        {objects: append(tokens(), open, ready, good), want: "the selector of Service"},
		"no certificate":     {objects: append(tokens(), service(), pod(corev1.ConditionTrue)), want: "mounts the audit listener's"},
		"no CA":              {objects: installed(noCA), want: "has no CA certificate under ca.crt"},
		"no leaf":            {objects: installed(noLeaf), want: "has no certificate under tls.crt"},
		"no name":            {objects: installed(unnamed), want: "names no host"},
		"token empty":        {objects: []runtime.Object{service(), ready, good, secret(importSecret, nil)}, want: "no token under the key token"},
		"user refused":       {objects: installed(good), refuse: whoAmI, want: "read your Kubernetes username"},
		"pod not ready":      {objects: append(tokens(), service(), pod(corev1.ConditionFalse, volumes()...), good), want: "is ready"},
		"forwarding refused": {objects: installed(good), refuse: "POST pods/" + podName, want: "port-forward to pod " + podName},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) { checkRefusal(t, served, test) })
	}
}

func TestImportNamesTheObjectItCannotRead(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, []string{listenerHost})
	certificate := ca.secret(served)
	ready := pod(corev1.ConditionTrue, volumes()...)
	cases := map[string]struct {
		without []runtime.Object
		request string
		object  string
		hint    string
	}{
		"service": {
			without: tokens(), request: "GET services/telark-exporter-audit", object: `Service "telark-exporter-audit"`,
			hint: "set features.releases.audit.ingest.enabled=true, or pass the namespace Telark runs in with -n",
		},
		"pod": {
			without: append(tokens(), service(), certificate), request: "GET pods/", object: `Pod "app.kubernetes.io/component=exporter"`,
			hint: "the exporter runs with these labels, check it with `telark check`",
		},
		"certificate": {
			without: append(tokens(), service(), ready), request: "GET secrets/" + tlsSecret, object: `Secret "` + tlsSecret + quote,
			hint: "it holds the audit listener's certificate, and the exporter's pod mounts it",
		},
		"token": {
			without: []runtime.Object{service(), ready, certificate}, request: "GET secrets/" + importSecret,
			object: `Secret "` + importSecret + quote,
			hint:   "it holds the audit listener's token under the key token, and the exporter's pod mounts it",
		},
	}
	for name, test := range cases {
		t.Run(name+" missing", func(t *testing.T) {
			checkRefusal(t, served, refusal{
				objects: test.without, want: "Error: " + test.object + ` not found in namespace "telark"` + notDefault + test.hint + lineEnd,
			})
		})
		t.Run(name+" refused", func(t *testing.T) {
			checkRefusal(t, served, refusal{
				objects: installed(certificate), refuse: test.request,
				want: "Error: not allowed to read " + test.object + ` in namespace "telark", so whether it exists is unknown: `,
			})
		})
	}
}

func TestAnUnavailableAPIServerIsNoMissingObject(t *testing.T) {
	fake := testutil.StartCluster(t, testutil.Cluster{Objects: tokens()})
	fake.Refuse("GET services/telark-exporter-audit", http.StatusConflict)
	result := run(t, fake, importCommand, logFile(t, createEvent))
	testutil.Equal(t, codeLabel, result.Code, one)
	testutil.Contains(t, stderrLabel, result.Stderr, `Error: read Service "telark-exporter-audit" in namespace "telark": `)
}

type stopper struct {
	strings.Builder
	stop context.CancelFunc
}

// Write ends the command at the first notice of a retry, so the test waits for none.
func (s *stopper) Write(text []byte) (int, error) {
	if strings.Contains(string(text), "trying again") {
		s.stop()
	}
	return s.Builder.Write(text)
}

func TestAReconnectThatCannotListThePodsIsRetried(t *testing.T) {
	ca := newAuthority(t)
	served := ca.issue(t, []string{listenerHost})
	target := &listener{}
	fake := testutil.StartCluster(t, testutil.Cluster{Listener: target.serve(t, served), Objects: installed(ca.secret(served))})
	target.reached = func() { fake.Refuse("GET pods/", http.StatusForbidden) }
	config := testutil.Kubeconfig(t, contextName, map[string]string{contextName: fake.URL})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stderr := &stopper{stop: cancel}
	code := root.Run(ctx, strings.NewReader(""), io.Discard, stderr, []string{auditCommand, importCommand, kubeFlag, config, logFile(t, createEvent)})
	testutil.Equal(t, codeLabel, code, one)
	testutil.Contains(t, stderrLabel, stderr.String(), "The batch was not stored, trying again in 1s: ")
	testutil.Contains(t, stderrLabel, stderr.String(), `not allowed to read Pod "app.kubernetes.io/component=exporter" in namespace "telark"`)
	testutil.Contains(t, stderrLabel, stderr.String(), "the import stopped before the end, run it again to finish it: context canceled")
	testutil.Equal(t, batchesLabel, len(target.batches), none)
}

func TestImportRefusesAnotherCertificate(t *testing.T) {
	ca, other := newAuthority(t), newAuthority(t)
	trusted := ca.issue(t, []string{listenerHost})
	for name, served := range map[string]tls.Certificate{
		"another CA":   other.issue(t, []string{listenerHost}),
		"another name": ca.issue(t, []string{"other.example.com"}),
	} {
		t.Run(name, func(t *testing.T) {
			target := &listener{}
			fake := testutil.StartCluster(t, testutil.Cluster{Listener: target.serve(t, served), Objects: installed(ca.secret(trusted))})
			result := run(t, fake, importCommand, logFile(t, createEvent))
			testutil.Equal(t, codeLabel, result.Code, one)
			testutil.Contains(t, stderrLabel, result.Stderr, "reach the audit listener: ")
			testutil.Contains(t, stderrLabel, result.Stderr, "x509: ")
			testutil.Equal(t, batchesLabel, len(target.batches), none)
		})
	}
}

func TestImportNeedsAFileAndACluster(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	fake := testutil.StartCluster(t, testutil.Cluster{})
	testutil.Contains(t, stderrLabel, run(t, fake, importCommand, missing).Stderr, "no such file")

	t.Setenv("KUBECONFIG", missing)
	path := logFile(t, createEvent)
	testutil.Contains(t, stderrLabel, testutil.Run(t, auditCommand, importCommand, path).Stderr, "no cluster selected")

	config := clientcmdapi.NewConfig()
	config.CurrentContext = contextName
	config.Contexts[contextName] = &clientcmdapi.Context{Cluster: contextName}
	config.Clusters[contextName] = &clientcmdapi.Cluster{Server: "https://" + listenerHost, CertificateAuthorityData: []byte("no PEM")}
	result := testutil.Run(t, auditCommand, importCommand, kubeFlag, testutil.WriteKubeconfig(t, config), path)
	testutil.Contains(t, stderrLabel, result.Stderr, "Error: ")
	testutil.Equal(t, codeLabel, result.Code, one)
}

func TestCtrlCEndsAPortForwardThatNeverOpens(t *testing.T) {
	ca := newAuthority(t)
	held := make(chan struct{})
	fake := testutil.StartCluster(t, testutil.Cluster{Held: held, Objects: installed(ca.secret(ca.issue(t, []string{listenerHost})))})
	t.Cleanup(func() { close(held) })
	config := testutil.Kubeconfig(t, contextName, map[string]string{contextName: fake.URL})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := testutil.StartUntil(ctx, io.Discard, auditCommand, importCommand, kubeFlag, config, logFile(t, createEvent))
	select {
	case <-held:
		cancel()
	case result := <-done:
		t.Fatalf("the import ended first: %s", result.Stderr)
	}
	result := testutil.Wait(t, done)
	testutil.Equal(t, codeLabel, result.Code, one)
	testutil.Contains(t, stderrLabel, result.Stderr, "context canceled")
}
