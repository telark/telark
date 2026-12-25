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

func TestScanSwitchKeepsTheVersionAndEveryValue(t *testing.T) {
	for command, want := range map[string]struct {
		first   string
		enabled bool
	}{enableCommand: {first: scannerOn, enabled: true}, disableCommand: {first: scannerOff}} {
		t.Run(command, func(t *testing.T) {
			cluster, kubeconfig := released(t, previous, setFlag, "app.tier=team", setFlag, extraEnabled)
			result := testutil.Run(t, scanCommand, command, kubeconfigFlag, kubeconfig)
			testutil.Equal(t, codeLabel, result.Code, passed)
			testutil.Equal(t, "first line", strings.HasPrefix(result.Stdout, want.first), true)
			testutil.Contains(t, stdoutLabel, result.Stdout, upgradedInPlace)
			testutil.Equal(t, keyChart, data(cluster, keyChart), previous)
			testutil.Equal(t, "kept tier", data(cluster, keyTier), "team")
			testutil.Equal(t, "kept extra", cluster.Find(configMaps, extraName) != nil, true)
			value, _ := runtimeSwitch(t, cluster, secondRelease, keyServices, keyScanner, keyEnabled)
			testutil.Equal(t, "services.scanner.enabled", value, any(want.enabled))
		})
	}
}

func TestScanSwitchRefusesACheckoutOfAnotherVersion(t *testing.T) {
	cluster, kubeconfig := released(t, previous)
	result := testutil.Run(t, scanCommand, enableCommand, kubeconfigFlag, kubeconfig, directoryFlag, chartDirectory)
	testutil.Equal(t, stderrLabel, result.Stderr,
		"Error: the chart in testdata/telark is version 0.0.0, not the installed 1.2.0: pass a checkout of the installed version\n")
	testutil.Equal(t, stdoutLabel, result.Stdout, "")
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, secondLabel, cluster.Find(secrets, secondRelease) == nil, true)
}

func TestScanSwitchWithoutARelease(t *testing.T) {
	_, kubeconfig := start(t)
	result := testutil.Run(t, scanCommand, enableCommand, kubeconfigFlag, kubeconfig)
	testutil.Equal(t, stderrLabel, result.Stderr, `Error: no Telark release in namespace "telark": install it with telark install`+"\n")
	testutil.Equal(t, codeLabel, result.Code, failed)
}
