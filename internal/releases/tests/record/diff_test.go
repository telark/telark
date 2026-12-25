package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/contract"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type m = map[string]any

var hashKey = []byte("hash-key")

func object(kind string, fields m) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: m{"apiVersion": "v1", "kind": kind}}
	for k, v := range fields {
		u.Object[k] = v
	}
	return u
}

// sealed is the record of a write that changed before into next.
func sealed(t *testing.T, before, next *unstructured.Unstructured) releases.Record {
	t.Helper()
	changes, texts, cut := releases.Diff(before, next, hashKey)
	rec := releases.Record{Producer: "p", Seq: one, Resource: "things", Write: &releases.Write{Truncated: cut, Changes: changes}}
	releases.Sealing{Keys: contract.Keys(t)}.Seal(&rec, texts)
	return rec
}

func readable(t *testing.T, rec *releases.Record) []string {
	t.Helper()
	return contract.Readable(t, contract.Keys(t), rec.Write.Changes, rec.Sealed())
}

func container(name, image string) m { return m{nameField: name, "image": image} }

func TestDiff(t *testing.T) {
	for _, tc := range []struct {
		name         string
		kind         string
		before, next m
		want         []string
	}{
		{"nothing", configMap, m{dataField: m{nameA: v1}}, m{dataField: m{nameA: v1}}, nil},
		{"values", configMap, m{dataField: m{nameA: v1, nameB: v2}}, m{dataField: m{nameA: "3", "c": "4"}},
			[]string{"change data.a 1>3", "remove data.b 2>", "add data.c >4"}},
		{"a whole tree", deploymentKind, m{}, m{"spec": m{"replicas": int64(three), "empty": m{}, "list": []any{valueX, int64(one)}}},
			[]string{"add spec.empty >{}", `add spec.list >["x",1]`, "add spec.replicas >3"}},
		{"status and server fields", deploymentKind,
			m{"status": m{"ready": int64(one)}, metaField: m{versionField: v1, "generation": int64(one), "labels": m{nameA: nameB}}},
			m{"status": m{"ready": int64(two)}, metaField: m{versionField: v2, "generation": int64(two), "labels": m{nameA: "c"}}},
			[]string{"change metadata.labels.a b>c"}},
		{"the last applied copy", configMap,
			m{metaField: m{"annotations": m{"kubectl.kubernetes.io/last-applied-configuration": "{1}", "note": nameA}}},
			m{metaField: m{"annotations": m{"kubectl.kubernetes.io/last-applied-configuration": "{2}", "note": nameB}}},
			[]string{"change metadata.annotations.note a>b"}},
		{"a container put first", deploymentKind,
			m{"containers": []any{container("web", "web:1")}},
			m{"containers": []any{container("proxy", "proxy:1"), container("web", "web:2")}},
			[]string{"add containers[proxy].image >proxy:1", "add containers[proxy].name >proxy", "change containers[web].image web:1>web:2"}},
		{"items without a name", "Service",
			m{"ports": []any{m{"port": int64(webPort)}}}, m{"ports": []any{m{"port": int64(webPort + one)}}},
			[]string{"change ports[0].port 80>81"}},
		{"items sharing a name", "Service",
			m{valueX: []any{m{nameField: nameA}, m{nameField: nameA}}}, m{valueX: []any{m{nameField: nameA}}},
			[]string{`change x [{"name":"a"},{"name":"a"}]>[{"name":"a"}]`}},
		{"another type", configMap, m{valueX: m{nameA: v1}}, m{valueX: v1}, []string{`change x {"a":"1"}>1`}},
		{"a likely secret", configMap, m{dataField: m{"db-password": "one"}}, m{dataField: m{"db-password": "two"}},
			[]string{"change data.db-password <secret>><secret>"}},
		{"a Secret", secretKind, m{dataField: m{nameA: "b25l"}}, m{dataField: m{nameA: "dHdv", nameB: "dHdv"}},
			[]string{"change data.a <secret>><secret>", "add data.b ><secret>"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := sealed(t, object(tc.kind, tc.before), object(tc.kind, tc.next))
			if got := readable(t, &rec); !slices.Equal(got, tc.want) || rec.Write.Truncated {
				t.Errorf("cut %v, got\n%s\nwant\n%s", rec.Write.Truncated, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestDiffOfOneSide(t *testing.T) {
	secret := object(secretKind, m{dataField: m{nameA: "b25l"}})
	for name, sides := range map[string][two]*unstructured.Unstructured{"created": {nil, secret}, "gone": {secret, nil}} {
		rec := sealed(t, sides[0], sides[1])
		if got := readable(t, &rec); len(got) != three || !strings.Contains(got[one], " data.a ") || strings.Contains(got[one], "b25l") {
			t.Errorf("%s: got %q, want 3 changes and no value of the Secret", name, got)
		}
	}
}

func TestDiffStopsAtItsLimit(t *testing.T) {
	data := m{}
	for i := range releases.MaxFieldPaths + fifty {
		data[fmt.Sprintf("key-%03d", i)] = "v"
	}
	for name, before := range map[string]m{"added": {}, "changed": {dataField: m{}}} {
		changes, _, cut := releases.Diff(object(configMap, before), object(configMap, m{dataField: data}), hashKey)
		if !cut || len(changes) != releases.MaxFieldPaths {
			t.Errorf("%s: cut %v with %d changes", name, cut, len(changes))
		}
	}
}

func TestLongValueIsCutBetweenCharacters(t *testing.T) {
	text := valueX + strings.Repeat("é", releases.MaxValueBytes)
	rec := sealed(t, object(configMap, m{}), object(configMap, m{dataField: m{nameA: text}}))
	want := "add data.a >" + text[:releases.MaxValueBytes-one]
	if got := readable(t, &rec); len(got) != one || got[none] != want {
		t.Errorf("got %d changes, want one with the longest whole characters in %d", len(got), releases.MaxValueBytes)
	}
}

func TestFingerprint(t *testing.T) {
	key := []byte("key")
	base := object(secretKind, m{dataField: m{nameA: "b25l"}, metaField: m{nameField: "s", versionField: v1}})
	first := releases.Fingerprint(key, base)
	for _, tc := range []struct {
		name string
		key  []byte
		next *unstructured.Unstructured
		same bool
	}{
		{"another version and status", key,
			object(secretKind, m{dataField: m{nameA: "b25l"}, metaField: m{nameField: "s", versionField: v2}, "status": m{nameA: nameB}}), true},
		{"another value", key, object(secretKind, m{dataField: m{nameA: "dHdv"}, metaField: m{nameField: "s"}}), false},
		{"another type", key, object(secretKind, m{dataField: m{nameA: "b25l"}, metaField: m{nameField: "s"}, "type": "Opaque"}), false},
		{"another key", []byte("other"), base, false},
	} {
		if got := releases.Fingerprint(tc.key, tc.next) == first; got != tc.same {
			t.Errorf("%s: same fingerprint = %v, want %v", tc.name, got, tc.same)
		}
	}
	if got := releases.Fingerprint(key, object(configMap, m{"bad": make(chan int)})); got != "" {
		t.Errorf("an object JSON cannot hold has fingerprint %q", got)
	}
}

func TestUnchanged(t *testing.T) {
	meta := func(version, manager string) m {
		return m{metaField: m{versionField: version, "managedFields": manager}}
	}
	base := object(configMap, meta(v1, nameA))
	if !releases.Unchanged(base, object(configMap, meta(v2, nameA))) {
		t.Error("a rewrite counts as a change")
	}
	if releases.Unchanged(base, object(configMap, meta(v2, nameB))) {
		t.Error("a moved managedFields entry counts as a rewrite")
	}
	if !releases.Unchanged(object(configMap, nil), object(configMap, nil)) {
		t.Error("two equal objects without metadata differ")
	}
}

// Only the start of a long value is kept, so only a secret in it, or cut by its end, masks the value.
func TestSecretInALongValue(t *testing.T) {
	const token = "eyJhbGciOiJI.eyJzdWIiOiIxMjM0NTY3ODkwIn0.c2ln"
	for _, tc := range []struct {
		name   string
		before int
		masked bool
	}{
		{"inside", hundred, true},
		{"cut by the end", releases.MaxValueBytes - twenty, true},
		{"beyond what is kept", ten * releases.MaxValueBytes, false},
	} {
		text := strings.Repeat(" ", tc.before) + token
		rec := sealed(t, object(configMap, m{}), object(configMap, m{dataField: m{nameA: text}}))
		hidden := rec.Write.Changes[none].NoNew == releases.WhySecret
		if hidden != tc.masked || strings.Contains(readable(t, &rec)[none], "eyJ") {
			t.Errorf("%s: masked = %v, want %v", tc.name, hidden, tc.masked)
		}
	}
}
