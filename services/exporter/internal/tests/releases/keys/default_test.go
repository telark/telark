package keys_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/yaml"
)

const (
	releasesSwitch = "RELEASES_ENABLED"
	ledgerDir      = "/ledger"
	ledgerMount    = exporter + " mounts " + ledgerDir
)

func releasesOff() map[string]any {
	return map[string]any{"features": map[string]any{"releases": map[string]any{"enabled": false}}}
}

func TestReleasesAreOnByDefault(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		given map[string]any
		want  []string
	}{
		"default": {map[string]any{}, []string{
			"Role gives get,update on " + hashName,
			"Role gives get,update on " + valueName,
			"Secret " + hashName,
			"Secret " + valueName,
			discovery + " RELEASES_ENABLED=true",
			discovery + " mounts /etc/telark/release-keys/fingerprint",
			discovery + " mounts /etc/telark/release-keys/value",
			exporter + " RELEASES_ENABLED=true",
			ledgerMount,
			exporter + " mounts /etc/telark/release-keys/value",
		}},
		// The ledger's folder stays: an existing ledger is kept.
		"turned off": {releasesOff(), []string{
			discovery + " RELEASES_ENABLED=false", exporter + " RELEASES_ENABLED=false", ledgerMount,
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rendered, err := objects(t, tc.given)
			if err != nil {
				t.Fatal(err)
			}
			got := releaseParts(t, rendered)
			slices.Sort(got)
			slices.Sort(tc.want)
			if !slices.Equal(got, tc.want) {
				t.Errorf("the chart renders for releases:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestReleasesNeedOneExporterReplica(t *testing.T) {
	t.Parallel()
	replicas := map[string]any{"exporter": map[string]any{"replicas": two}}
	shared := map[string]any{"persistence": map[string]any{"storageClass": "efs-sc"}}
	if _, err := objects(t, map[string]any{"app": shared, "services": replicas}); err == nil ||
		!strings.Contains(err.Error(), "--set features.releases.enabled=false") {
		t.Errorf("two replicas with releases on: %v", err)
	}
	off := releasesOff()
	off["app"], off["services"] = shared, replicas
	if _, err := objects(t, off); err != nil {
		t.Errorf("two replicas with releases off: %v", err)
	}
}

// releaseParts lists all the chart renders for releases, the audit listener and the pairing policies included.
func releaseParts(t *testing.T, rendered []string) (parts []string) {
	t.Helper()
	for _, document := range rendered {
		var object metav1.PartialObjectMetadata
		decode(t, document, &object)
		if strings.Contains(object.Name, "-release-") || strings.Contains(object.Name, "audit") || strings.Contains(object.Name, "pairing") {
			parts = append(parts, object.Kind+" "+object.Name)
		}
		if strings.HasSuffix(object.Kind, "Role") {
			var role rbacv1.Role
			decode(t, document, &role)
			parts = append(parts, keyRights(object.Kind, role.Rules)...)
		}
		if object.Kind == "Deployment" {
			var workload appsv1.Deployment
			decode(t, document, &workload)
			for _, container := range workload.Spec.Template.Spec.Containers {
				parts = append(parts, releaseUses(workload.Name, &container)...)
			}
		}
	}
	return parts
}

func decode(t *testing.T, document string, into any) {
	t.Helper()
	if err := yaml.Unmarshal([]byte(document), into); err != nil {
		t.Fatalf("%v in %s", err, document)
	}
}

func keyRights(kind string, rules []rbacv1.PolicyRule) (parts []string) {
	for _, rule := range rules {
		for _, name := range rule.ResourceNames {
			if name == valueName || name == hashName {
				parts = append(parts, fmt.Sprintf("%s gives %s on %s", kind, strings.Join(rule.Verbs, ","), name))
			}
		}
	}
	return parts
}

func releaseUses(workload string, container *corev1.Container) (parts []string) {
	for _, env := range container.Env {
		if env.Name == releasesSwitch {
			parts = append(parts, workload+" "+env.Name+"="+env.Value)
		}
	}
	for _, mount := range container.VolumeMounts {
		if mount.MountPath == ledgerDir || strings.HasPrefix(mount.MountPath, "/etc/telark/release-keys/") {
			parts = append(parts, workload+" mounts "+mount.MountPath)
		}
	}
	return parts
}
