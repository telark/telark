package kube

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/kube"
	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
)

const (
	namespace      = "telark"
	partOf         = "telark"
	current        = "current"
	other          = "other"
	contextFlag    = "--context"
	kubeconfigFlag = "--kubeconfig"
	twoWarnings    = 2
	stderrLabel    = "stderr"
	codeLabel      = "code"
)

// Two clusters that report different Telark versions, so each test can tell which one the CLI reached.
func twoClusters(t *testing.T) string {
	t.Helper()
	servers := map[string]string{
		current: testutil.APIServer(t, testutil.Deployment(namespace, "exporter-service", partOf, "0.2.3", "ghcr.io/telark/exporter:0.2.3")),
		other:   testutil.APIServer(t, testutil.Deployment(namespace, "exporter-service", partOf, "0.3.0", "ghcr.io/telark/exporter:0.3.0")),
	}
	return testutil.Kubeconfig(t, current, servers)
}

func TestClusterSelection(t *testing.T) {
	cases := []struct {
		name        string
		env         bool
		args        []string
		wantVersion string
	}{
		{"kubeconfig flag, current context", false, nil, `"version": "0.2.3"`},
		{"kubeconfig flag, context flag", false, []string{contextFlag, other}, `"version": "0.3.0"`},
		{"KUBECONFIG variable", true, nil, `"version": "0.2.3"`},
		{"KUBECONFIG variable, context flag", true, []string{contextFlag, other}, `"version": "0.3.0"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			kubeconfig := twoClusters(t)
			args := []string{"version", "-o", "json"}
			if c.env {
				t.Setenv("KUBECONFIG", kubeconfig)
			} else {
				args = append(args, kubeconfigFlag, kubeconfig)
			}
			result := testutil.Run(t, append(args, c.args...)...)
			testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeSuccess)
			testutil.Contains(t, "stdout", result.Stdout, c.wantVersion)
		})
	}
}

func TestCompleteContexts(t *testing.T) {
	result := testutil.Run(t, "__complete", kubeconfigFlag, twoClusters(t), contextFlag, "")
	testutil.Equal(t, "completions", result.Stdout, "current\nother\n:4\n")
}

// With no kubeconfig file, or one without a current context, the error names the flags that pick a cluster.
func TestNoClusterSelected(t *testing.T) {
	cases := map[string]string{
		"KUBECONFIG names a missing file": "/nonexistent/kubeconfig",
		"no current context":              testutil.Kubeconfig(t, "", map[string]string{current: testutil.ClosedServer(t)}),
	}
	for name, kubeconfig := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("KUBECONFIG", kubeconfig)
			result := testutil.Run(t, "version")
			testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeFailure)
			testutil.Contains(t, stderrLabel, result.Stderr, "Error: no cluster selected: pass --kubeconfig or --context, or set KUBECONFIG\n")
		})
	}
}

func TestCompleteContextsWithoutKubeconfig(t *testing.T) {
	result := testutil.Run(t, "__complete", kubeconfigFlag, "/nonexistent/kubeconfig", contextFlag, "")
	testutil.Equal(t, "completions", result.Stdout, ":1\n")
}

// Each distinct warning prints once, the way kubectl prints it, however many requests carried it: never as a klog line.
func TestWarningsPrintOnceLikeKubectl(t *testing.T) {
	cluster := testutil.StartCluster(t, testutil.Cluster{Objects: []runtime.Object{
		testutil.Deployment(namespace, "exporter-service", partOf, "0.2.3", "ghcr.io/telark/exporter:0.2.3"),
	}})
	cluster.Warn(`unknown field "spec.reset"`)
	cluster.Warn("deprecated API")
	kubeconfig := testutil.Kubeconfig(t, current, map[string]string{current: cluster.URL})
	result := testutil.Run(t, "version", kubeconfigFlag, kubeconfig)
	testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeSuccess)
	testutil.Contains(t, stderrLabel, result.Stderr, "Warning: unknown field \"spec.reset\"\nWarning: deprecated API\n")
	testutil.Equal(t, "warnings", strings.Count(result.Stderr, "Warning: "), twoWarnings)
}

// The chart's own lookups of Kyverno's legacy kinds stay silent, at every version served; any other warning still prints.
func TestKyvernoLegacyKindWarningsAreDropped(t *testing.T) {
	cluster := testutil.StartCluster(t, testutil.Cluster{Objects: []runtime.Object{
		testutil.Deployment(namespace, "exporter-service", partOf, "0.2.3", "ghcr.io/telark/exporter:0.2.3"),
	}})
	legacy := []string{
		"v1 ClusterPolicy", "v1 Policy", "v2 CleanupPolicy", "v2 ClusterCleanupPolicy", "v2 PolicyException", "v2beta1 ClusterPolicy",
	}
	for _, kind := range legacy {
		cluster.Warn("kyverno.io/" + kind + " is deprecated and will be removed in a future release; migrate to policies.kyverno.io")
	}
	printed := []string{
		"kyverno.io/v2alpha1 GlobalContextEntry is deprecated; use kyverno.io/v2",
		"policies.kyverno.io/v1alpha1 PolicyException is deprecated and will be removed",
	}
	for _, text := range printed {
		cluster.Warn(text)
	}
	result := testutil.Run(t, "version", kubeconfigFlag, testutil.Kubeconfig(t, current, map[string]string{current: cluster.URL}))
	testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeSuccess)
	testutil.Contains(t, stderrLabel, result.Stderr, "Warning: "+strings.Join(printed, "\nWarning: ")+"\n")
	testutil.Equal(t, "warnings", strings.Count(result.Stderr, "Warning: "), len(printed))
}

// Helm's action config reads the cluster through RESTClientGetter, so its clients print warnings the same way.
func TestHelmClientsPrintWarningsLikeKubectl(t *testing.T) {
	cluster := testutil.StartCluster(t, testutil.Cluster{})
	cluster.Warn("Kyverno ClusterPolicy is deprecated")
	var stderr bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetErr(&stderr)
	flags := kube.AddFlags(cmd)
	if err := cmd.ParseFlags([]string{kubeconfigFlag, testutil.Kubeconfig(t, current, map[string]string{current: cluster.URL})}); err != nil {
		t.Fatal(err)
	}
	config, err := flags.RESTClientGetter().ToRESTConfig()
	if err != nil {
		t.Fatal(err)
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	for range twoWarnings {
		if _, err := client.Discovery().ServerVersion(); err != nil {
			t.Fatal(err)
		}
	}
	testutil.Equal(t, stderrLabel, stderr.String(), "Warning: Kyverno ClusterPolicy is deprecated\n")
}
