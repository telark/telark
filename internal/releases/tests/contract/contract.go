package contract

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	SigningKey = "contract-signing-key"
	HashKey    = "contract-hash-key"
	Producer   = "contract/1"
	Epoch      = 1000

	keyByte  = "k"
	keyBytes = 32
	none     = 0
	few      = 1
	many     = 3
	created  = 1_767_323_045

	markConfig     = "plainmarkerconfig"
	markKey        = "plainmarkerkey"
	markEnv        = "plainmarkerenv"
	markAnnotation = "plainmarkerannotation"
	markPassword   = "plainmarkerpassword"
)

type m = map[string]any

// Case is one write the recorder sees, and what a reader with the keys must get back.
type Case struct {
	Group    string
	Resource string
	Before   *unstructured.Unstructured
	After    *unstructured.Unstructured
	Want     []string
}

// Markers are texts no rule knows as a secret, but for the password. None may show anywhere outside a sealed value.
func Markers() []string {
	return []string{markConfig, markKey, markEnv, markAnnotation, markPassword}
}

func Keys(t testing.TB) *releases.Keys {
	t.Helper()
	keys, err := releases.LoadKeys(base64.StdEncoding.EncodeToString([]byte(strings.Repeat(keyByte, keyBytes))), "", HashKey)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func Cases() []Case {
	return []Case{
		{
			Resource: "configmaps",
			Before:   object("v1", "ConfigMap", "1", m{"data": m{"mode": markConfig, "password": markPassword}}),
			After:    object("v1", "ConfigMap", "2", m{"data": m{"mode": "b", "password": "c", markKey: markConfig}}),
			Want: []string{
				"change data.mode " + markConfig + ">b", "change data.password <secret>><secret>", "add data." + markKey + " >" + markConfig,
			},
		},
		{
			Group: "apps", Resource: "deployments",
			Before: object("apps/v1", "Deployment", "1", deployment(few, "a")),
			After:  object("apps/v1", "Deployment", "2", deployment(many, markEnv), markAnnotation),
			Want: []string{
				"add metadata.annotations." + markKey + " >" + markAnnotation, "change spec.replicas 1>3",
				"change spec.template.spec.containers[web].env[MODE].value a>" + markEnv,
			},
		},
	}
}

func deployment(replicas int64, env string) m {
	web := m{"name": "web", "env": []any{m{"name": "MODE", "value": env}}}
	return m{"spec": m{"replicas": replicas, "template": m{"spec": m{"containers": []any{web}}}}}
}

func object(api, kind, version string, fields m, notes ...string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: fields}
	u.SetAPIVersion(api)
	u.SetKind(kind)
	u.SetNamespace("shop")
	u.SetName("web")
	u.SetUID("uid-1")
	u.SetResourceVersion(version)
	u.SetCreationTimestamp(metav1.Unix(created, none))
	for _, note := range notes {
		u.SetAnnotations(map[string]string{markKey: note})
	}
	return u
}

// Record is what a producer makes of the case. Tests that need a stream entry pass it to releases.Encode.
func (c *Case) Record(seq uint64, sealing releases.Sealing) releases.Record {
	changes, texts, cut := releases.Diff(c.Before, c.After, []byte(HashKey))
	rec := releases.Record{
		Kind: releases.KindWrite, Producer: Producer, Seq: seq, Epoch: Epoch,
		HashKeyID: releases.HashKeyID([]byte(HashKey)), At: c.After.GetCreationTimestamp().UTC(),
		Group: c.Group, Resource: c.Resource, Namespace: c.After.GetNamespace(),
		Write: &releases.Write{
			Name: c.After.GetName(), UID: string(c.After.GetUID()), Version: c.After.GetResourceVersion(),
			Previous: c.Before.GetResourceVersion(), Event: releases.EventModified, Truncated: cut, Changes: changes,
			Fingerprint: releases.Fingerprint([]byte(HashKey), c.After),
		},
	}
	sealing.Seal(&rec, texts)
	return rec
}

// Check opens the values, which come from the record or from the value store, and compares them with the case.
func (c *Case) Check(t testing.TB, keys *releases.Keys, changes []releases.Change, sealed []releases.Sealed) {
	t.Helper()
	if got := Readable(t, keys, changes, sealed); !slices.Equal(got, c.Want) {
		t.Errorf("%s: got\n%s\nwant\n%s", c.Resource, strings.Join(got, "\n"), strings.Join(c.Want, "\n"))
	}
}

// Readable gives each change as "op path old>new", with the reason in brackets for a value that was not stored.
func Readable(t testing.TB, keys *releases.Keys, changes []releases.Change, sealed []releases.Sealed) []string {
	t.Helper()
	texts := map[string]string{}
	for i := range sealed {
		text, err := keys.Open(&sealed[i])
		if err != nil {
			t.Errorf("a value of %s: %v", sealed[i].Path, err)
		}
		texts[sealed[i].Hash] = text
	}
	show := func(ref, why string) string {
		if why != "" {
			return "<" + why + ">"
		}
		return texts[ref]
	}
	out := make([]string, none, len(changes))
	for _, c := range changes {
		path := c.Path
		if c.Name != "" || c.NoName != "" {
			path = show(c.Name, c.NoName)
		}
		out = append(out, fmt.Sprintf("%s %s %s>%s", c.Op, path, show(c.Old, c.NoOld), show(c.New, c.NoNew)))
	}
	return out
}

// NoMarker fails if data shows one of the markers. The message names no marker but its number.
func NoMarker(t testing.TB, where, data string) {
	t.Helper()
	for i, mark := range Markers() {
		if strings.Contains(data, mark) || strings.Contains(data, base64.StdEncoding.EncodeToString([]byte(mark))) {
			t.Errorf("%s shows marker %d", where, i)
		}
	}
}
