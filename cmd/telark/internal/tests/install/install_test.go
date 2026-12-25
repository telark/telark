package install

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/cmd/telark/internal/tests/testutil"
	"k8s.io/apimachinery/pkg/runtime"
)

const (
	kyvernoWebhook = "kyverno-resource-validating-webhook-cfg"
	bundledKyverno = "kyverno.enabled=true"
	preChecks      = `✔ Kubernetes v1.34.0 is 1.34 or newer
✔ You can create the 16 kinds of objects the chart installs
✔ standard is the default StorageClass, for the volume claims
‼ No Kyverno runs in the cluster, so protection plans only record unless the install adds the bundled one
✔ No data from an earlier install
✔ The nodes have 4.00 CPU and 8.0 GiB free, enough for Telark's 0.14 CPU and 0.3 GiB
`
	installedPrevious = `Installed Telark 1.2.0 in namespace "telark".
Next:
  telark check
  telark auth enroll --email test@example.com
`
	dryRunOutput = `Dry run of Telark 1.2.0 in namespace "telark": nothing changed.
Values:
features:
  rbac:
    adminEmail: test@example.com
    enabled: true
Objects:
  ConfigMap                          1
  CustomResourceDefinition           2
`
	installWrites = "PATCH configmaps/telark-settings, PATCH customresourcedefinitions.apiextensions.k8s.io/accessroles.telark.io, " +
		"PATCH customresourcedefinitions.apiextensions.k8s.io/categories.telark.io, PATCH namespaces/telark, POST secrets/, " +
		"PUT secrets/sh.helm.release.v1.telark.v1"
	cosignArguments = "verify ghcr.io/telark/charts/telark@%s " +
		"--certificate-identity https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v1.2.0 " +
		"--certificate-oidc-issuer https://token.actions.githubusercontent.com\n"
	cosignPasses     = "exit 0"
	unbuiltDirectory = "testdata/unbuilt"
	valuesFile       = "app:\n  tier: team\n  persistence:\n    storageClass: standard\n"
	valuesName       = "values.yaml"
	keyAdmin         = "admin"
	keyRBAC          = "rbac"
)

func TestInstall(t *testing.T) {
	cluster, kubeconfig := start(t)
	result := install(t, kubeconfig, previous)
	testutil.Equal(t, stdoutLabel, result.Stdout, preChecks+noCosign+installedPrevious)
	testutil.Equal(t, stderrLabel, result.Stderr, "")
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, keyTier, data(cluster, keyTier), "free")
	testutil.Equal(t, keyAdmin, data(cluster, keyAdmin), adminEmail)
	testutil.Equal(t, keyRBAC, data(cluster, keyRBAC), "true")
	testutil.Equal(t, keyChart, data(cluster, keyChart), previous)
	testutil.Equal(t, releaseLabel, status(cluster, firstRelease), deployed)
	testutil.Equal(t, "namespace created", cluster.Find("namespaces", namespace) != nil, true)
	writes := cluster.Writes()
	requests := make([]string, none, len(writes))
	for _, write := range writes {
		requests = append(requests, write.Request)
		if strings.HasPrefix(write.Request, "PATCH") {
			testutil.Equal(t, write.Request+" field manager", write.Query.Get("fieldManager"), "helm")
		}
	}
	slices.Sort(requests)
	testutil.Equal(t, writesLabel, strings.Join(requests, ", "), installWrites)
}

func TestInstallValues(t *testing.T) {
	file := filepath.Join(t.TempDir(), valuesName)
	if err := os.WriteFile(file, []byte(valuesFile), readable); err != nil {
		t.Fatal(err)
	}
	cluster, kubeconfig := start(t, testutil.KyvernoWebhook(kyvernoWebhook))
	result := testutil.Run(t, installCommand, kubeconfigFlag, kubeconfig, versionFlag, previous, "-f", file,
		setFlag, "features.rbac.enabled=true", setFlag, "features.rbac.adminEmail="+adminEmail)
	for _, line := range []string{
		"✔ standard exists, for the volume claims\n",
		"✔ Kyverno runs in the cluster: protection plans use it with kyverno.enabled=false\n",
		"enough for Telark's 0.14 CPU and 0.3 GiB\n",
		"telark auth enroll --email test@example.com\n",
	} {
		testutil.Contains(t, stdoutLabel, result.Stdout, line)
	}
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, keyTier, data(cluster, keyTier), "team")
}

func TestInstallChecksWhatTheValuesSet(t *testing.T) {
	cases := map[string]checkCase{
		"volumes the operator creates": {
			args: []string{setFlag, "app.persistence.storageClass=-"},
			line: "✔ app.persistence.storageClass=- binds the volume claims to volumes you create\n",
		},
		"a StorageClass the cluster lacks": {
			args: []string{setFlag, "app.persistence.storageClass=fast"}, code: failed,
			line: "× app.persistence.storageClass=\"fast\" doesn't exist in this cluster (kubectl get storageclass lists them)\n",
		},
		"the bundled model runtime": {
			args: []string{setFlag, "ollama.enabled=true"},
			line: "enough for Telark with Ollama's 0.39 CPU and 1.8 GiB\n",
		},
		"no Kyverno to use": {
			line: "‼ No Kyverno runs in the cluster, so protection plans only record unless the install adds the bundled one\n",
		},
		"the bundled Kyverno with none running": {
			args: []string{setFlag, bundledKyverno},
			line: "✔ No other Kyverno runs in the cluster\n",
		},
		"the bundled Kyverno beside another": {
			objects: []runtime.Object{testutil.KyvernoWebhook(kyvernoWebhook)},
			args:    []string{setFlag, bundledKyverno}, code: failed,
			line: "× Kyverno already runs in this cluster (kyverno-resource-validating-webhook-cfg): to use it, set kyverno.enabled=false\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, kubeconfig := start(t, c.objects...)
			result := install(t, kubeconfig, previous, c.args...)
			testutil.Contains(t, stdoutLabel, result.Stdout, c.line)
			testutil.Equal(t, codeLabel, result.Code, c.code)
		})
	}
}

// Without --bootstrap-admin the release runs with RBAC off, and the next step is the admin password.
func TestInstallSingleAdmin(t *testing.T) {
	cluster, kubeconfig := start(t)
	result := testutil.Run(t, installCommand, kubeconfigFlag, kubeconfig, versionFlag, previous)
	testutil.Contains(t, stdoutLabel, result.Stdout, "Installed Telark 1.2.0 in namespace \"telark\".\nNext:\n  telark check\n"+
		"  helm get notes telark -n telark (how to read the admin password)\n")
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, keyAdmin, data(cluster, keyAdmin), "")
	testutil.Equal(t, keyRBAC, data(cluster, keyRBAC), "false")
}

func TestInstallRefusesBadSettings(t *testing.T) {
	cases := map[string]refusalCase{
		"RBAC without a bootstrap admin": {[]string{setFlag, "features.rbac.enabled=true"},
			"Error: pass --bootstrap-admin <email>: RBAC (features.rbac.enabled) requires the bootstrap admin (features.rbac.adminEmail)\n"},
		"a missing values file": {[]string{adminFlag, adminEmail, "-f", "testdata/missing.yaml"},
			"Error: open testdata/missing.yaml: no such file or directory\n"},
		"an argument": {[]string{"extra"}, "Error: unknown command \"extra\" for \"telark install\"\n"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := start(t)
			result := testutil.Run(t, append([]string{installCommand, kubeconfigFlag, kubeconfig}, c.args...)...)
			testutil.Equal(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, stdoutLabel, result.Stdout, "")
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, writesLabel, len(cluster.Writes()), none)
		})
	}
}

func TestInstallWithoutACluster(t *testing.T) {
	t.Setenv("KUBECONFIG", t.TempDir()+"/missing")
	result := testutil.Run(t, installCommand, adminFlag, adminEmail)
	testutil.Equal(t, stderrLabel, result.Stderr, "Error: no cluster selected: pass --kubeconfig or --context, or set KUBECONFIG\n")
	testutil.Equal(t, codeLabel, result.Code, failed)
}

func TestInstallStopsOnAFailedPreCheck(t *testing.T) {
	cluster, kubeconfig := start(t, testutil.KyvernoWebhook(kyvernoWebhook))
	result := install(t, kubeconfig, previous, setFlag, bundledKyverno)
	testutil.Contains(t, stdoutLabel, result.Stdout, "× Kyverno already runs in this cluster (kyverno-resource-validating-webhook-cfg)")
	testutil.Equal(t, "signature checked", strings.Contains(result.Stdout, "signature"), false)
	testutil.Equal(t, stderrLabel, result.Stderr, "Error: 1 of 6 checks failed\n")
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, writesLabel, len(cluster.Writes()), none)
}

func TestInstallChartErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	cases := map[string]refusalCase{
		"the CLI's own version, never published": {nil, unpublished},
		"an archive that isn't a chart": {
			[]string{versionFlag, broken}, "Error: load the chart from ghcr.io/telark/charts/telark:1.3.1-broken: ",
		},
		"an older signed chart under a newer tag": {
			[]string{versionFlag, replaced},
			"Error: ghcr.io/telark/charts/telark:1.3.2 holds the chart 1.2.0: the registry served another version\n",
		},
		"a missing chart directory": {[]string{directoryFlag, missing}, "Error: load the chart from " + missing + ": "},
		"a chart directory without its subcharts": {[]string{directoryFlag, unbuiltDirectory},
			"Error: the chart in testdata/unbuilt lacks its subcharts, so build them first (make deps, or helm dependency build): "},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			cluster, kubeconfig := start(t)
			result := testutil.Run(t, append([]string{installCommand, kubeconfigFlag, kubeconfig, adminFlag, adminEmail}, c.args...)...)
			testutil.Equal(t, stdoutLabel, result.Stdout, preChecks)
			testutil.Contains(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, writesLabel, len(cluster.Writes()), none)
		})
	}
}

func TestInstallWithAnUnreadableRegistryConfig(t *testing.T) {
	unreadableRegistryConfig(t)
	_, kubeconfig := start(t)
	result := install(t, kubeconfig, previous)
	testutil.Contains(t, stderrLabel, result.Stderr, registryConfigError)
	testutil.Equal(t, codeLabel, result.Code, failed)
}

func TestInstallWithASavedLogin(t *testing.T) {
	denied := `failed to perform "FetchReference" on source: GET "https://ghcr.io/v2/telark/charts/telark/manifests/1.2.0": ` +
		`GET "https://ghcr.io/token?scope=repository%3Atelark%2Fcharts%2Ftelark%3Apull&service=ghcr.io": ` +
		"response status code 403: denied: denied"
	cases := map[string]loginCase{
		"a login that works is used":         {login: http.StatusOK, anonymous: http.StatusForbidden},
		"a login refused as forbidden":       {login: http.StatusForbidden, anonymous: http.StatusOK},
		"a login refused as unauthenticated": {login: http.StatusUnauthorized, anonymous: http.StatusOK},
		"a pull refused with and without it": {
			login: http.StatusUnauthorized, anonymous: http.StatusForbidden, code: failed,
			stderr: "Error: pull the chart ghcr.io/telark/charts/telark:1.2.0: " + denied +
				" (retried without a saved login, after ghcr.io answered 401): if a login for ghcr.io is saved, " +
				"remove it (docker logout ghcr.io, helm registry logout ghcr.io) and try again\n",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			savedLogin(t)
			registry.RequireToken(t, c.login, c.anonymous)
			cluster, kubeconfig := start(t)
			result := install(t, kubeconfig, previous)
			testutil.Equal(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, codeLabel, result.Code, c.code)
			testutil.Equal(t, "installed", cluster.Find(secrets, firstRelease) != nil, c.code == passed)
		})
	}
}

// cosign reads the same saved login, and a stale one fails its check of a public chart.
func TestInstallChecksTheSignatureWithoutASavedLogin(t *testing.T) {
	savedLogin(t)
	cosign(t, `[ -d "$DOCKER_CONFIG" ] && [ ! -e "$DOCKER_CONFIG/config.json" ]`)
	_, kubeconfig := start(t)
	result := install(t, kubeconfig, previous)
	testutil.Contains(t, stdoutLabel, result.Stdout, "✔ The chart's signature is valid: ")
	testutil.Equal(t, codeLabel, result.Code, passed)
}

func TestInstallWithoutATemporaryFolder(t *testing.T) {
	cosign(t, cosignPasses)
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))
	cluster, kubeconfig := start(t)
	result := install(t, kubeconfig, previous)
	testutil.Contains(t, stdoutLabel, result.Stdout, "× The chart's signature doesn't verify: ")
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, writesLabel, len(cluster.Writes()), none)
}

func TestInstallSignature(t *testing.T) {
	cases := map[string]signatureCase{
		"a valid signature": {
			script: cosignPasses, line: "✔ The chart's signature is valid: ghcr.io/telark/charts/telark@" + registry.Digest(previous) + "\n",
		},
		"a signature that doesn't verify": {
			script: "echo 'Error: no matching signatures' >&2\necho 'error during command execution: no signatures found' >&2\nexit 1",
			line:   "× The chart's signature doesn't verify: error during command execution: no signatures found\n",
			stderr: "Error: 1 of 1 checks failed\n", code: failed,
		},
		"a cosign that fails without a word": {
			script: "exit 3", line: "× The chart's signature doesn't verify: exit status 3\n",
			stderr: "Error: 1 of 1 checks failed\n", code: failed,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			arguments := cosign(t, c.script)
			cluster, kubeconfig := start(t)
			result := install(t, kubeconfig, previous)
			testutil.Contains(t, stdoutLabel, result.Stdout, preChecks+c.line)
			testutil.Equal(t, stderrLabel, result.Stderr, c.stderr)
			testutil.Equal(t, codeLabel, result.Code, c.code)
			testutil.Equal(t, "installed", cluster.Find(secrets, firstRelease) != nil, c.code == passed)
			testutil.Equal(t, "cosign arguments", arguments(), fmt.Sprintf(cosignArguments, registry.Digest(previous)))
		})
	}
}

// A chart before 0.3.0 wasn't signed on its tag, so it is refused, and a cosign that would pass changes nothing.
func TestInstallRefusesChartsBeforeTagSigning(t *testing.T) {
	refused := "× %s predates the charts signed on their release tag: pick a newer release\n"
	cases := map[string]unsignedCase{
		"a branch-signed release":                   {version: branchSigned},
		"a branch-signed release, cosign installed": {version: branchSigned, cosign: true},
		"an older version":                          {version: unsigned},
		"an older version, cosign installed":        {version: unsigned, cosign: true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.cosign {
				cosign(t, cosignPasses)
			}
			cluster, kubeconfig := start(t)
			result := install(t, kubeconfig, c.version)
			testutil.Equal(t, stdoutLabel, result.Stdout, preChecks+fmt.Sprintf(refused, c.version))
			testutil.Equal(t, stderrLabel, result.Stderr, "Error: 1 of 1 checks failed\n")
			testutil.Equal(t, codeLabel, result.Code, failed)
			testutil.Equal(t, writesLabel, len(cluster.Writes()), none)
		})
	}
}

// A candidate of 0.3.0 is signed on its own tag, so cosign checks it with that identity like any later chart.
func TestInstallFirstTagSignedCandidate(t *testing.T) {
	arguments := cosign(t, cosignPasses)
	cluster, kubeconfig := start(t)
	result := install(t, kubeconfig, firstCandidate)
	testutil.Equal(t, codeLabel, result.Code, passed)
	want := strings.ReplaceAll(fmt.Sprintf(cosignArguments, registry.Digest(firstCandidate)), previous, firstCandidate)
	testutil.Equal(t, "cosign arguments", arguments(), want)
	testutil.Equal(t, releaseLabel, status(cluster, firstRelease), deployed)
}

func TestInstallFromAChartDirectory(t *testing.T) {
	cluster, kubeconfig := start(t)
	result := testutil.Run(t, installCommand, kubeconfigFlag, kubeconfig, adminFlag, adminEmail, directoryFlag, chartDirectory)
	testutil.Contains(t, stdoutLabel, result.Stdout, "‼ The chart comes from testdata/telark, so its signature isn't checked\n"+
		`Installed Telark 0.0.0 in namespace "telark".`)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, keyChart, data(cluster, keyChart), "0.0.0")
}

func TestInstallOverARelease(t *testing.T) {
	_, kubeconfig := start(t)
	install(t, kubeconfig, previous)
	result := install(t, kubeconfig, previous)
	testutil.Equal(t, stderrLabel, result.Stderr, "Error: install: release name check failed: cannot reuse a name that is still in use\n")
	testutil.Equal(t, codeLabel, result.Code, failed)
}

func TestInstallWaits(t *testing.T) {
	cluster, kubeconfig := start(t)
	result := install(t, kubeconfig, previous, waitFlag)
	testutil.Equal(t, stdoutLabel, result.Stdout, preChecks+noCosign+installedPrevious)
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, releaseLabel, status(cluster, firstRelease), deployed)
}

func TestInstallDryRun(t *testing.T) {
	cluster, kubeconfig := start(t)
	result := install(t, kubeconfig, previous, dryRunFlag)
	testutil.Equal(t, stdoutLabel, result.Stdout, preChecks+noCosign+dryRunOutput)
	testutil.Equal(t, stderrLabel, result.Stderr, "")
	testutil.Equal(t, codeLabel, result.Code, passed)
	testutil.Equal(t, writesLabel, len(cluster.Writes()), none)
}

func TestInstallDryRunWriteFailures(t *testing.T) {
	_, kubeconfig := start(t)
	arguments := []string{installCommand, kubeconfigFlag, kubeconfig, adminFlag, adminEmail, versionFlag, previous, dryRunFlag}
	counter := &limitedWriter{left: unlimited}
	testutil.Equal(t, codeLabel, testutil.RunTo(t, counter, arguments...).Code, passed)
	for written := range unlimited - counter.left {
		result := testutil.RunTo(t, &limitedWriter{left: written}, arguments...)
		testutil.Equal(t, stderrLabel, result.Stderr, writeFailed)
		testutil.Equal(t, codeLabel, result.Code, failed)
	}
}

func TestInstallWriteFailure(t *testing.T) {
	cluster, kubeconfig := start(t)
	result := testutil.RunTo(t, testutil.FailingWriter{}, installCommand, kubeconfigFlag, kubeconfig, adminFlag, adminEmail, versionFlag, previous)
	testutil.Equal(t, stderrLabel, result.Stderr, writeFailed)
	testutil.Equal(t, codeLabel, result.Code, failed)
	testutil.Equal(t, releaseLabel, status(cluster, firstRelease), deployed)
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.left == none {
		return none, testutil.ErrWrite
	}
	w.left--
	return len(p), nil
}
