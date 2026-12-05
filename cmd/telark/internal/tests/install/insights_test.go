package install

import (
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	insightsCommand = "insights"
	enableCommand   = "enable"
	disableCommand  = "disable"
	thirdRelease    = "sh.helm.release.v1.telark.v3"
	keyOllama       = "ollama"
	keyEnabled      = "enabled"
	keyApp          = "app"
	switchedOff     = "Setting ollama.enabled=false on the installed 1.2.0, every other value kept.\n"
	switchedOn      = "Setting ollama.enabled=true on the installed 1.2.0, every other value kept.\n"
	sameRelease     = "✔ 1.2.0 is the release already installed\n"
	upgradedInPlace = "Upgraded Telark to 1.2.0 in namespace \"telark\".\n"
	runtimeRoom     = "enough for Ollama's 0.25 CPU and 1.5 GiB\n"
)

func switchRuntime(t *testing.T, kubeconfig, command string, args ...string) testutil.Result {
	t.Helper()
	return testutil.Run(t, append([]string{insightsCommand, command, kubeconfigFlag, kubeconfig}, args...)...)
}

func runtimeSwitch(t *testing.T, cluster *testutil.FakeCluster, release string, path ...string) (value any, held bool) {
	t.Helper()
	_, stored := storedRelease(t, cluster, release)
	value, held, err := unstructured.NestedFieldNoCopy(stored.Config, path...)
	if err != nil {
		t.Fatal(err)
	}
	return value, held
}

// The CLI's own version is never published, so a switch that pulled it instead of the installed one would fail.
func TestInsightsSwitchKeepsTheVersionAndEveryValue(t *testing.T) {
	cluster, kubeconfig := released(t, previous, modeFlag, "minimal", setFlag, extraEnabled)
	for _, step := range []struct {
		command, release, first string
		want                    bool
	}{
		{command: disableCommand, release: secondRelease, first: switchedOff, want: false},
		{command: enableCommand, release: thirdRelease, first: switchedOn, want: true},
	} {
		result := switchRuntime(t, kubeconfig, step.command)
		testutil.Equal(t, codeLabel, result.Code, passed)
		testutil.Equal(t, "first line", strings.HasPrefix(result.Stdout, step.first), true)
		testutil.Contains(t, stdoutLabel, result.Stdout, sameRelease)
		testutil.Contains(t, stdoutLabel, result.Stdout, upgradedInPlace)
		// Telark's pods already count as taken, so only turning the runtime on asks the nodes for room, and for Ollama's alone.
		testutil.Equal(t, "node capacity line", strings.Contains(result.Stdout, runtimeRoom), step.want)
		testutil.Equal(t, keyChart, data(cluster, keyChart), previous)
		testutil.Equal(t, "kept mode", data(cluster, keyMode), "minimal")
		testutil.Equal(t, "kept extra", cluster.Find(configMaps, extraName) != nil, true)
		value, _ := runtimeSwitch(t, cluster, step.release, keyOllama, keyEnabled)
		testutil.Equal(t, "ollama.enabled", value, any(step.want))
		_, held := runtimeSwitch(t, cluster, step.release, keyApp, keyOllama)
		testutil.Equal(t, "app.ollama", held, false)
	}
}

// Helm takes app.ollama.enabled first, so a stored one would keep the runtime as it was.
func TestInsightsSwitchDropsThePre020Key(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	storeValues(t, cluster, map[string]any{
		keyAuth:   map[string]any{keyBootstrap: map[string]any{"admin": adminEmail}},
		keyOllama: map[string]any{keyEnabled: true},
	})
	result := switchRuntime(t, kubeconfig, disableCommand)
	testutil.Equal(t, codeLabel, result.Code, passed)
	_, held := runtimeSwitch(t, cluster, secondRelease, keyApp, keyOllama, keyEnabled)
	testutil.Equal(t, "app.ollama.enabled", held, false)
	value, _ := runtimeSwitch(t, cluster, secondRelease, keyOllama, keyEnabled)
	testutil.Equal(t, "ollama.enabled", value, any(false))
	testutil.Equal(t, "kept admin", data(cluster, "admin"), adminEmail)
}

func TestInsightsSwitchFromAChartDirectory(t *testing.T) {
	cases := map[string]struct {
		directory, line string
		code            int
	}{
		"a checkout of the installed version": {
			directory: oldChart, code: passed, line: "‼ The chart comes from testdata/telark-0.2, so its signature isn't checked\n",
		},
		"a checkout of another version": {
			directory: chartDirectory, code: failed,
			line: "Error: the chart in testdata/telark is version 0.0.0, not the installed 0.2.0: pass a checkout of the installed version\n",
		},
		"a missing checkout": {directory: "testdata/missing", code: failed, line: "Error: load the chart from testdata/missing: "},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous, directoryFlag, oldChart)
			result := switchRuntime(t, kubeconfig, enableCommand, directoryFlag, c.directory)
			testutil.Contains(t, "output", result.Stdout+result.Stderr, c.line)
			testutil.Equal(t, codeLabel, result.Code, c.code)
			testutil.Equal(t, "upgraded", cluster.Find(secrets, secondRelease) != nil, c.code == passed)
		})
	}
}

// A release that stores the switch on already runs Ollama, whose requests the nodes' free capacity has left out.
func TestInsightsEnableAgainAsksForNoRoom(t *testing.T) {
	_, kubeconfig := released(t, previous, setFlag, "ollama.enabled=true")
	result := switchRuntime(t, kubeconfig, enableCommand)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Contains(t, stdoutLabel, result.Stdout, upgradedInPlace)
	testutil.Equal(t, "node capacity line", strings.Contains(result.Stdout, runtimeRoom), false)
}

// A chart before 0.2.0 reads only app.ollama.enabled: the switch would report an upgrade that changed nothing.
func TestInsightsSwitchRefusesAReleaseBeforeTheKey(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	releases, release := storedRelease(t, cluster, firstRelease)
	release.Chart.Metadata.Version = "0.1.2"
	if err := releases.Update(firstRelease, release); err != nil {
		t.Fatal(err)
	}
	result := switchRuntime(t, kubeconfig, enableCommand)
	testutil.Equal(t, stderrLabel, result.Stderr,
		"Error: the installed 0.1.2 reads no ollama.enabled, which this command sets: run telark upgrade first\n")
	testutil.Equal(t, stdoutLabel, result.Stdout, "")
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, secondLabel, cluster.Find(secrets, secondRelease) == nil, true)
}

func TestInsightsSwitchWithoutARelease(t *testing.T) {
	_, kubeconfig := start(t)
	result := switchRuntime(t, kubeconfig, enableCommand)
	testutil.Equal(t, stderrLabel, result.Stderr, `Error: no Telark release in namespace "telark": install it with telark install`+"\n")
	testutil.Equal(t, stdoutLabel, result.Stdout, "")
	testutil.Equal(t, codeLabel, result.Code, failed)
}

func TestInsightsSwitchWriteFailure(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	result := testutil.RunTo(t, testutil.FailingWriter{}, insightsCommand, enableCommand, kubeconfigFlag, kubeconfig)
	testutil.Equal(t, stderrLabel, result.Stderr, writeFailed)
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, secondLabel, cluster.Find(secrets, secondRelease) == nil, true)
}
