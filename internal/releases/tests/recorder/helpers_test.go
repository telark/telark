package recorder

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
)

const signingKey = "signing-key"

var (
	start   = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	errDown = errors.New("valkey is down")
	shop    = kinformers.Stream{Resource: schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, Namespace: "shop"}
	config  = kinformers.Stream{Resource: schema.GroupVersionResource{Version: "v1", Resource: "configmaps"}, Namespace: "shop"}
	bank    = kinformers.Stream{Resource: shop.Resource, Namespace: "bank"}
	scope   = releases.Scope{Resources: []string{"configmaps", "deployments.apps"}, Excluded: []string{"kube-system"}}
)

func at(seconds int) time.Time { return start.Add(time.Duration(seconds) * time.Second) }

type outbox struct {
	entries []string
	epoch   string
	fails   bool
}

func (o *outbox) Send(_ context.Context, entries []string) error {
	if o.fails {
		return errDown
	}
	o.entries = append(o.entries, entries...)
	return nil
}

func (o *outbox) Epoch(context.Context) (string, error) {
	if o.epoch == "" {
		return "", errDown
	}
	return o.epoch, nil
}

type rig struct {
	*recorder.Recorder

	t       *testing.T
	to      outbox
	created map[string]time.Time
	apps    []string
	onApps  func()
}

func newRig(t *testing.T) *rig {
	r := &rig{t: t, created: map[string]time.Time{}, apps: []string{"web"}, onApps: func() {}}
	r.Recorder = recorder.New(recorder.Options{
		Producer: "replica/1", SigningKey: signingKey, Started: start,
		Apps: func(*unstructured.Unstructured) []string {
			r.onApps()
			return r.apps
		},
		Created: r.createdAt,
	})
	r.SetKeys([]byte("key"), nil)
	return r
}

func (r *rig) createdAt(ns string) time.Time { return r.created[ns] }

func scoped(t *testing.T) *rig {
	r := newRig(t)
	r.Scope(scope, at(none))
	r.is("scope")
	return r
}

func (r *rig) take() []releases.Record {
	r.t.Helper()
	r.Flush(r.t.Context(), &r.to)
	out := make([]releases.Record, none, len(r.to.entries))
	for _, entry := range r.to.entries {
		rec, err := releases.Decode(signingKey, entry)
		if err != nil {
			r.t.Fatal(err)
		}
		out = append(out, rec)
	}
	r.to.entries = nil
	return out
}

// is compares what was recorded since the last look, one short line per record.
func (r *rig) is(want ...string) []releases.Record {
	r.t.Helper()
	recs := r.take()
	got := make([]string, none, len(recs))
	for i := range recs {
		got = append(got, line(&recs[i]))
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("recorded\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	return recs
}

func line(rec *releases.Record) string {
	out := rec.Kind
	if rec.Resource != "" {
		out += " " + rec.Namespace + "/" + schema.GroupResource{Group: rec.Group, Resource: rec.Resource}.String()
	}
	if rec.Reason != "" {
		out += " " + rec.Reason
	}
	if !rec.Since.IsZero() {
		out += fmt.Sprintf(" since %d", int(rec.Since.Sub(start).Seconds()))
	}
	names := make([]string, none, len(rec.Objects)+len(rec.Through))
	for _, o := range rec.Objects {
		names = append(names, " "+o.Name+"@"+o.Version)
	}
	if w := rec.Write; w != nil {
		out += fmt.Sprintf(" %s %s %s>%s", w.Event, w.Name, w.Previous, w.Version)
	}
	for _, pos := range rec.Through {
		names = append(names, fmt.Sprintf(" %s/%s:%d", pos.Namespace, pos.Resource, int(pos.Through.Sub(start).Seconds())))
	}
	return out + strings.Join(names, "")
}

func object(name, version string, change ...func(*unstructured.Unstructured)) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"apiVersion": "apps/v1", "kind": "Deployment"}}
	u.SetName(name)
	u.SetNamespace("shop")
	u.SetUID(types.UID("uid-" + name))
	u.SetResourceVersion(version)
	for _, c := range change {
		c(u)
	}
	return u
}

func field(value any, path ...string) func(*unstructured.Unstructured) {
	return func(u *unstructured.Unstructured) {
		if err := unstructured.SetNestedField(u.Object, value, path...); err != nil {
			panic(err)
		}
	}
}

func deleting(u *unstructured.Unstructured) {
	when := metav1.NewTime(at(five))
	u.SetDeletionTimestamp(&when)
}

func managed(entries ...metav1.ManagedFieldsEntry) func(*unstructured.Unstructured) {
	return func(u *unstructured.Unstructured) { u.SetManagedFields(entries) }
}

func items(objects ...*unstructured.Unstructured) []*unstructured.Unstructured { return objects }
