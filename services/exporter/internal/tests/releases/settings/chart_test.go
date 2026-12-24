package settings

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"helm.sh/helm/v4/pkg/chart/common"
	"helm.sh/helm/v4/pkg/chart/common/util"
	"helm.sh/helm/v4/pkg/chart/v2/loader"
	"helm.sh/helm/v4/pkg/engine"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"sigs.k8s.io/yaml"
)

const (
	chartDir  = "../../../../../../charts/telark"
	exporter  = "telark-exporter-service"
	release   = "telark"
	running   = "TELARK_VERSION"
	workloads = "deployments.yaml"
	prefix    = "RELEASES_"
	// tagged is the chart's own version, which has a git tag.
	tagged   = "0.5.0"
	page     = "docs/lost-release-key.md"
	link     = "https://github.com/telark/telark/blob/v" + tagged + "/" + page
	checksum = "b7cab618e281b1ee7484e7b706a96e2135fbb6e072c2a573a7dab4e87d7f2385"

	variables = 7
	longest   = 36_500 * 24 * time.Hour
	wide      = 1 << 40
)

// render gives what the chart sets for the exporter. Its numbers are what Helm makes of a values file.
func render(t *testing.T, releases, service string) (map[string]string, error) {
	t.Helper()
	loaded, err := loader.Load(chartDir)
	if err != nil {
		t.Fatal(err)
	}
	loaded.Metadata.AppVersion = tagged
	// The subcharts and the other objects take most of the time.
	loaded.SetDependencies()
	loaded.Templates = slices.DeleteFunc(loaded.Templates, func(file *common.File) bool {
		return path.Ext(file.Name) != ".tpl" && path.Base(file.Name) != workloads
	})
	var given map[string]any
	text := "{features: {releases: {enabled: true" + releases + "}}, services: {exporter: {replicas: 1" + service + "}}}"
	if err := yaml.Unmarshal([]byte(text), &given); err != nil {
		t.Fatal(err)
	}
	values, err := util.ToRenderValues(loaded, given,
		common.ReleaseOptions{Name: release, Namespace: release, IsInstall: true}, common.DefaultCapabilities)
	if err != nil {
		return nil, err
	}
	files, err := engine.Render(loaded, values)
	if err != nil {
		t.Fatal(err)
	}
	for file, text := range files {
		if path.Base(file) != workloads {
			continue
		}
		for document := range strings.SplitSeq(text, "\n---") {
			var found appsv1.Deployment
			if err := yaml.Unmarshal([]byte(document), &found); err != nil {
				t.Fatal(err)
			}
			if found.Name == exporter {
				return environment(&found), nil
			}
		}
	}
	t.Fatal("the chart renders no exporter")
	return nil, nil
}

func environment(exporter *appsv1.Deployment) map[string]string {
	set := map[string]string{}
	for _, container := range exporter.Spec.Template.Spec.Containers {
		for _, env := range container.Env {
			if strings.HasPrefix(env.Name, prefix) || env.Name == running {
				set[env.Name] = env.Value
			}
		}
	}
	return set
}

func TestTheExporterReadsWhatTheChartSets(t *testing.T) {
	t.Setenv("TELARK_EVENTS_SIGNING_KEY", signingKey)
	for name, tc := range map[string]struct {
		values   string
		days     time.Duration
		maxBytes int64
	}{
		"defaults": {"", usual, roomy},
		"large":    {", retentionDays: 36500, maxDiskMi: 1048576", longest, wide},
		"smallest": {", retentionDays: 7, maxDiskMi: 64", shortest, smallest},
	} {
		t.Run(name, func(t *testing.T) {
			env, err := render(t, tc.values, "")
			if err != nil {
				t.Fatal(err)
			}
			if len(env) != variables {
				t.Errorf("the chart sets %v", env)
			}
			for variable, value := range env {
				t.Setenv(variable, value)
			}
			got, err := envmanager.ReadReleases()
			if err != nil {
				t.Fatal(err)
			}
			if !got.Enabled || got.Retention != tc.days || got.MaxBytes != tc.maxBytes || got.AuditIngest ||
				got.ValueKeySecret != "telark-release-value-key" || got.FingerprintKeySecret != "telark-release-fingerprint-key" {
				t.Errorf("settings = %+v", got)
			}
		})
	}
}

func TestTheDocsLinkNamesAPageThatExists(t *testing.T) {
	if _, err := os.Stat(filepath.Join(chartDir, "../..", page)); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TELARK_EVENTS_SIGNING_KEY", signingKey)
	for name, tc := range map[string]struct{ service, want string }{
		"default":            {"", link},
		"own release tag":    {", version: 0.4.1", link},
		"tag and digest":     {", version: '0.4.0@sha256:" + checksum + "'", link},
		"dev tag":            {", version: 0.4.0-dev", page},
		"dev tag and digest": {", version: '0.4.0-dev@sha256:" + checksum + "'", page},
		"digest only":        {", repository: exporter@sha256, version: " + checksum, page},
		"tag of a mirror":    {", version: stable", page},
	} {
		t.Run(name, func(t *testing.T) {
			env, err := render(t, "", tc.service)
			if err != nil {
				t.Fatal(err)
			}
			for variable, value := range env {
				t.Setenv(variable, value)
			}
			if got := lostKeyMessage(t); !strings.Contains(got, " No backup? See "+tc.want+". ") {
				t.Errorf("%s = %q, message %q", running, env[running], got)
			}
		})
	}
}

// lostKeyMessage is what the exporter says after its value key is gone for good.
func lostKeyMessage(t *testing.T) string {
	t.Helper()
	settings, err := envmanager.ReadReleases()
	if err != nil {
		t.Fatal(err)
	}
	secrets := fake.NewClientset(
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: settings.ValueKeySecret, Namespace: release}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: settings.FingerprintKeySecret, Namespace: release}},
	).CoreV1().Secrets(release)
	cfg := settings.Runner(secrets, nil).Keys
	cfg.Dir = t.TempDir()
	keeper := keys.Open(t.Context(), cfg)
	if err := keeper.Check(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := secrets.Delete(t.Context(), settings.ValueKeySecret, metav1.DeleteOptions{}); err != nil {
		t.Fatal(err)
	}
	err = keeper.Check(t.Context())
	if err == nil {
		t.Fatal("a lost key is no error")
	}
	return err.Error()
}

// What the exporter refuses must fail the install, not the pod.
func TestTheChartRefusesWhatTheExporterRefuses(t *testing.T) {
	for values, field := range map[string]string{
		", retentionDays: 6":     "retentionDays",
		", retentionDays: 36501": "retentionDays",
		", maxDiskMi: 63":        "maxDiskMi",
		", maxDiskMi: 16777217":  "maxDiskMi",
	} {
		if _, err := render(t, values, ""); err == nil || !strings.Contains(err.Error(), "/features/releases/"+field) {
			t.Errorf("the chart takes %q: %v", values, err)
		}
	}
}
