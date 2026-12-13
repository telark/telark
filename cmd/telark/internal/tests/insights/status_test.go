package insights

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/constants"
	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	namespace      = "telark"
	contextName    = "test"
	insights       = "insights"
	statusCommand  = "status"
	kubeconfigFlag = "--kubeconfig"
	outputFlag     = "-o"
	missingConfig  = "/nonexistent/kubeconfig"
	kubeconfigEnv  = "KUBECONFIG"
	codeLabel      = "code"
	stdoutLabel    = "stdout"
	stderrLabel    = "stderr"
	nameLabel      = "app.kubernetes.io/name"
	model          = "granite4:350m"
	runtimeReady   = "The bundled model runtime (Ollama) has 1 of 1 pods ready.\n"
	runtimeOff     = "The bundled model runtime (Ollama) isn't installed.\n"
	onePod         = 1
	noPod          = 0
)

type report struct {
	Runtime  runtimePods           `json:"runtime"`
	Insights telarkconfig.AIConfig `json:"insights"`
}

type runtimePods struct {
	Installed bool  `json:"installed"`
	ReadyPods int32 `json:"readyPods"`
	Pods      int32 `json:"pods"`
}

func kubeconfig(t *testing.T, fake *testutil.FakeCluster) string {
	t.Helper()
	return testutil.Kubeconfig(t, contextName, map[string]string{contextName: fake.URL})
}

func telarkConfig(enabled bool) runtime.Object {
	return testutil.Resource("telark.io/v1alpha1", "TelarkConfig", namespace, "default",
		map[string]any{"spec": map[string]any{"ai": map[string]any{"enabled": enabled, "model": model}}})
}

func ollama(instance string, ready int32) *appsv1.Deployment {
	deployment := testutil.Deployment(namespace, instance+"-ollama", "", "0.13.0", "ollama/ollama:0.13.0")
	deployment.Labels[nameLabel] = "ollama"
	deployment.Labels[testutil.LabelInstance] = instance
	deployment.Status.ReadyReplicas = ready
	return deployment
}

func status(t *testing.T, fake *testutil.FakeCluster, args ...string) testutil.Result {
	t.Helper()
	return testutil.Run(t, append([]string{insights, statusCommand, kubeconfigFlag, kubeconfig(t, fake)}, args...)...)
}

// Only the release's own Ollama counts: the exporter shares its instance label, another release's Ollama its name.
func TestStatusPrintsTheRuntimeAndTheSettings(t *testing.T) {
	cases := []struct {
		name    string
		objects []runtime.Object
		want    string
	}{
		{
			name:    "a ready runtime, Insights on",
			objects: []runtime.Object{ollama(testutil.Release, onePod), telarkConfig(true)},
			want:    runtimeReady + "Insights is on, with the model granite4:350m.\n",
		},
		{
			name:    "a starting runtime",
			objects: []runtime.Object{ollama(testutil.Release, noPod), ollama("other", onePod), telarkConfig(true)},
			want:    "The bundled model runtime (Ollama) has 0 of 1 pods ready.\nInsights is on, with the model granite4:350m.\n",
		},
		{
			name:    "no runtime, Insights off",
			objects: []runtime.Object{testutil.ExporterDeployment("0.3.0"), ollama("other", onePod), telarkConfig(false)},
			want:    runtimeOff + "Insights is off. Its model is granite4:350m.\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := testutil.StartCluster(t, testutil.Cluster{Objects: c.objects})
			result := status(t, fake)
			testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeSuccess)
			testutil.Equal(t, stdoutLabel, result.Stdout, c.want)
			if writes := fake.Writes(); len(writes) != 0 {
				t.Errorf("writes: got %v, want none", writes)
			}
		})
	}
}

func TestStatusAsJSONOrYAML(t *testing.T) {
	fake := testutil.StartCluster(t, testutil.Cluster{Objects: []runtime.Object{ollama(testutil.Release, onePod), telarkConfig(true)}})
	result := status(t, fake, outputFlag, "json")
	testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeSuccess)
	var got report
	if err := json.Unmarshal([]byte(result.Stdout), &got); err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "runtime", got.Runtime, runtimePods{Installed: true, ReadyPods: onePod, Pods: onePod})
	testutil.Equal(t, "insights", got.Insights, telarkconfig.AIConfig{Enabled: true, Model: model})
	yaml := status(t, fake, outputFlag, "yaml")
	testutil.Contains(t, stdoutLabel, yaml.Stdout, "readyPods: 1\n")
}

func TestStatusFails(t *testing.T) {
	cases := []struct {
		name    string
		objects []runtime.Object
		refuse  string
		stdout  bool
		want    string
	}{
		{
			name:    "the Deployments can't be listed",
			objects: []runtime.Object{telarkConfig(true)},
			refuse:  "GET deployments.apps/",
			want:    `Error: list the model runtime's Deployments in namespace "telark": GET deployments.apps/ is refused for this test` + "\n",
		},
		{name: "no TelarkConfig", want: "Error: read TelarkConfig default: the server could not find the requested resource\n"},
		{name: "stdout fails", objects: []runtime.Object{telarkConfig(true)}, stdout: true, want: "Error: write failed\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := testutil.StartCluster(t, testutil.Cluster{Objects: c.objects})
			if c.refuse != "" {
				fake.Refuse(c.refuse, http.StatusInternalServerError)
			}
			result := status(t, fake)
			if c.stdout {
				result = testutil.RunTo(t, testutil.FailingWriter{}, insights, statusCommand, kubeconfigFlag, kubeconfig(t, fake))
			}
			testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeFailure)
			testutil.Equal(t, stderrLabel, result.Stderr, c.want)
		})
	}
}

func TestStatusNeedsACluster(t *testing.T) {
	t.Setenv(kubeconfigEnv, missingConfig)
	result := testutil.Run(t, insights, statusCommand)
	testutil.Equal(t, codeLabel, result.Code, constants.ExitCodeFailure)
	testutil.Equal(t, stderrLabel, result.Stderr, "Error: no cluster selected: pass --kubeconfig or --context, or set KUBECONFIG\n")
}
