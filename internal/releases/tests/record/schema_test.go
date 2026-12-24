package record

import (
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestOnlyChosenKeysAreHidden(t *testing.T) {
	const (
		chosen    = "chosen"
		coreV1    = "v1"
		specField = "spec"
		immutable = "immutable"
	)
	hidden := releases.HideKey(hashKey, chosen)
	set := m{chosen: valueX}
	for _, tc := range []struct {
		name, api, kind string
		fields          m
		want            []string
	}{
		{"data", coreV1, configMap, m{dataField: set, "binaryData": set, immutable: true}, []string{"binaryData.*", "data.*", immutable}},
		{"metadata", coreV1, configMap, m{metaField: m{"labels": set, "annotations": set, "finalizers": []any{valueX}}},
			[]string{"metadata.annotations.*", "metadata.finalizers", "metadata.labels.*"}},
		{"selectors", coreV1, "Service", m{specField: m{"selector": set, "ports": []any{m{nameField: "http", "port": int64(webPort)}}}},
			[]string{"spec.ports[http].name", "spec.ports[http].port", "spec.selector.*"}},
		{"a pod template", "apps/v1", deploymentKind, m{specField: m{"template": m{specField: m{
			"nodeSelector": set, "volumes": []any{m{nameField: "v", "emptyDir": m{"medium": valueX}}},
			"containers": []any{m{nameField: web, "resources": m{"limits": set}}},
		}}}}, []string{
			"spec.template.spec.containers[web].name", "spec.template.spec.containers[web].resources.limits.*",
			"spec.template.spec.nodeSelector.*", "spec.template.spec.volumes[v].emptyDir.medium", "spec.template.spec.volumes[v].name",
		}},
		{"a field Kubernetes does not have", "apps/v1", deploymentKind, m{specField: m{chosen: m{chosen: valueX}}}, []string{"spec.*.*"}},
		{"below a plain value", coreV1, configMap, m{immutable: set}, []string{"immutable.*"}},
		{"a custom resource", "example.com/v1", "Widget", m{metaField: m{nameField: web, "labels": set}, chosen: []any{m{nameField: valueX}}},
			[]string{"*." + releases.HideKey(hashKey, "[x]") + "." + releases.HideKey(hashKey, nameField), "metadata.labels.*", "metadata.name"}},
	} {
		u := &unstructured.Unstructured{Object: m{"apiVersion": tc.api, "kind": tc.kind}}
		next := u.DeepCopy()
		for k, v := range tc.fields {
			next.Object[k] = v
		}
		changes, _, _ := releases.Diff(u, next, hashKey)
		got := make([]string, none, len(changes))
		for _, c := range changes {
			got = append(got, strings.ReplaceAll(c.Path, hidden, "*"))
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q\nwant %q", tc.name, got, tc.want)
		}
	}
}

func TestHideKey(t *testing.T) {
	a := releases.HideKey(hashKey, nameA)
	if a != releases.HideKey(hashKey, nameA) || a == releases.HideKey(hashKey, nameB) || a == releases.HideKey([]byte("other"), nameA) {
		t.Error("a hidden key must depend on the name and the hashing key alone")
	}
}

// The name of a hidden key can itself be a secret someone pasted in the wrong place.
func TestKeyThatIsASecretIsNotStored(t *testing.T) {
	rec := sealed(t, object(configMap, m{}), object(configMap, m{dataField: m{"AKIAABCDEFGHIJKLMNOP": valueX}}))
	if c := rec.Write.Changes[none]; c.NoName != releases.WhySecret || c.Name != "" {
		t.Errorf("got %+v", c)
	}
}
