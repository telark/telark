package install

import (
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
)

const (
	scanCommand = "scan"
	keyServices = "services"
	keyScanner  = "scanner"
	scannerOn   = "Setting services.scanner.enabled=true on the installed 1.2.0, every other value kept.\n"
	scannerOff  = "Setting services.scanner.enabled=false on the installed 1.2.0, every other value kept.\n"
)

func withScanner(t *testing.T, cluster *testutil.FakeCluster) {
	t.Helper()
	releases, release := storedRelease(t, cluster, firstRelease)
	if release.Chart.Values == nil {
		release.Chart.Values = map[string]any{}
	}
	release.Chart.Values[keyServices] = map[string]any{keyScanner: map[string]any{keyEnabled: false}}
	if err := releases.Update(firstRelease, release); err != nil {
		t.Fatal(err)
	}
}

func TestScanSwitchKeepsTheVersionAndEveryValue(t *testing.T) {
	for command, want := range map[string]struct {
		first   string
		enabled bool
	}{enableCommand: {first: scannerOn, enabled: true}, disableCommand: {first: scannerOff}} {
		t.Run(command, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous, modeFlag, "minimal", setFlag, extraEnabled)
			withScanner(t, cluster)
			result := testutil.Run(t, scanCommand, command, kubeconfigFlag, kubeconfig)
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, "first line", strings.HasPrefix(result.Stdout, want.first), true)
			testutil.Contains(t, stdoutLabel, result.Stdout, upgradedInPlace)
			testutil.Equal(t, keyChart, data(cluster, keyChart), previous)
			testutil.Equal(t, "kept mode", data(cluster, keyMode), "minimal")
			testutil.Equal(t, "kept extra", cluster.Find(configMaps, extraName) != nil, true)
			value, _ := runtimeSwitch(t, cluster, secondRelease, keyServices, keyScanner, keyEnabled)
			testutil.Equal(t, "services.scanner.enabled", value, any(want.enabled))
		})
	}
}

func TestScanSwitchRefusals(t *testing.T) {
	cases := map[string]struct {
		prepare func(*testing.T, *testutil.FakeCluster)
		args    []string
		stderr  string
	}{
		"a chart without the scanner": {
			prepare: func(*testing.T, *testutil.FakeCluster) {},
			stderr:  "Error: the installed 1.2.0 ships no image scanner: run telark upgrade first\n",
		},
		"a checkout of another version": {
			prepare: withScanner, args: []string{directoryFlag, chartDirectory},
			stderr: "Error: the chart in testdata/telark is version 0.0.0, not the installed 1.2.0: pass a checkout of the installed version\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous)
			c.prepare(t, cluster)
			result := testutil.Run(t, append([]string{scanCommand, enableCommand, kubeconfigFlag, kubeconfig}, c.args...)...)
			testutil.Equal(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, stdoutLabel, result.Stdout, "")
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, secondLabel, cluster.Find(secrets, secondRelease) == nil, true)
		})
	}
}

func TestScanSwitchWithoutARelease(t *testing.T) {
	_, kubeconfig := start(t)
	result := testutil.Run(t, scanCommand, enableCommand, kubeconfigFlag, kubeconfig)
	testutil.Equal(t, stderrLabel, result.Stderr, `Error: no Telark release in namespace "telark": install it with telark install`+"\n")
	testutil.Equal(t, codeLabel, result.Code, failed)
}
