package recorder

import (
	"reflect"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

type edit = func(*unstructured.Unstructured)

func TestWhatAWriteSaysOfItself(t *testing.T) {
	ready := field(int64(one), "status", "ready")
	scaled := field(int64(three), "spec", "replicas")
	for _, tc := range []struct {
		name         string
		kind         watch.EventType
		before, next []edit
		want         releases.Write
	}{
		{"spec change", watch.Modified, nil, []edit{scaled}, releases.Write{Changes: []releases.Change{{}}}},
		{"status only", watch.Modified, nil, []edit{ready}, releases.Write{StatusOnly: true}},
		{"spec and status", watch.Modified, nil, []edit{ready, scaled}, releases.Write{Changes: []releases.Change{{}}}},
		{"version only", watch.Modified, nil, nil, releases.Write{VersionOnly: true}},
		{"missed generation", watch.Modified, []edit{field(int64(one), metaField, "generation")},
			[]edit{field(int64(three), metaField, "generation")}, releases.Write{Skipped: true}},
		{"delete with a finalizer", watch.Modified, nil, []edit{deleting},
			releases.Write{DeleteStart: true, DeletedAt: at(five), Changes: []releases.Change{{}}}},
		{"write while being deleted", watch.Modified, []edit{deleting}, []edit{deleting, ready},
			releases.Write{Terminating: true, StatusOnly: true, DeletedAt: at(five)}},
		{"delete", watch.Deleted, nil, nil, releases.Write{}},
		{"last finalizer gone", watch.Deleted, []edit{deleting}, []edit{deleting}, releases.Write{Terminating: true, DeletedAt: at(five)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := scoped(t)
			r.Listed(shop, items(object(nameA, v1, tc.before...)), v1, at(1))
			_ = r.take()
			r.Event(shop, tc.kind, object(nameA, v2, tc.next...), at(2))
			got := *r.take()[0].Write
			if len(got.Changes) != len(tc.want.Changes) {
				t.Errorf("changes %v", got.Changes)
			}
			if got.Fingerprint == "" || got.UID != "uid-a" || got.Previous != v1 || !reflect.DeepEqual(got.Apps, []string{"web"}) {
				t.Errorf("write %+v", got)
			}
			want := tc.want
			want.Name, want.UID, want.Version, want.Previous, want.Event = nameA, "uid-a", v2, v1, string(tc.kind)
			want.Changes, want.Apps, want.Fingerprint, want.DeletedAt = got.Changes, got.Apps, got.Fingerprint, want.DeletedAt.Local()
			got.DeletedAt = got.DeletedAt.Local()
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  %+v\nwant %+v", got, want)
			}
		})
	}
}

func TestManagersAWriteTouched(t *testing.T) {
	entry := func(manager string, second int, fields string) metav1.ManagedFieldsEntry {
		when := metav1.NewTime(at(second))
		return metav1.ManagedFieldsEntry{
			Manager: manager, Operation: metav1.ManagedFieldsOperationUpdate, Time: &when, FieldsV1: metav1.NewFieldsV1(fields),
		}
	}
	timeless := metav1.ManagedFieldsEntry{Manager: "timeless", Operation: metav1.ManagedFieldsOperationApply}
	r := scoped(t)
	before := managed(entry("idle", one, noFields), entry(movedManager, one, noFields), entry(shrunkManager, one, `{"a":1}`), timeless)
	after := managed(entry("idle", one, noFields), entry(movedManager, two, noFields), entry(shrunkManager, one, noFields),
		timeless, entry("new", two, noFields), entry("ancient-changes", two, noFields))
	r.Listed(shop, items(object(nameA, v1, before)), v1, at(one))
	_ = r.take()
	r.Event(shop, watch.Modified, object(nameA, v2, after), at(two))
	got := map[string]bool{}
	for _, m := range r.take()[none].Write.Managers {
		got[m.Name] = m.Bumped
	}
	if want := map[string]bool{movedManager: true, shrunkManager: false, "new": true, "ancient-changes": false}; !reflect.DeepEqual(got, want) {
		t.Errorf("touched %v, want %v", got, want)
	}
}

// An object whose app cannot be told anymore keeps the app it was last seen in.
func TestAppsOutliveTheirGrouping(t *testing.T) {
	r := scoped(t)
	r.Listed(shop, nil, v1, at(one))
	r.Event(shop, watch.Added, object(nameA, v2), at(two))
	r.apps = nil
	r.Event(shop, watch.Deleted, object(nameA, "3"), at(three))
	r.Event(shop, watch.Added, object("b", "4"), at(four))
	recs := r.take()
	if got := recs[two].Write.Apps; !reflect.DeepEqual(got, []string{"web"}) {
		t.Errorf("deleted object is in %v", got)
	}
	if got := recs[three].Write.Apps; got != nil {
		t.Errorf("object of no app is in %v", got)
	}
}

// Every way a secret can sit in an object, through every record that is made of it.
func TestNoSecretReachesARecord(t *testing.T) {
	const planted = "hunter2"
	secret := func(name, version, value string) *unstructured.Unstructured {
		u := object(name, version, field(value, dataField, "plain"), field(value, "stringData", "note"),
			field(value, metaField, "annotations", "kubectl.kubernetes.io/last-applied-configuration"),
			field(value, metaField, "annotations", "copy"))
		u.SetKind("Secret")
		return u
	}
	workload := func(version, value string) *unstructured.Unstructured {
		return object("web", version,
			field([]any{map[string]any{
				"name": "web", "args": []any{"--token=" + value, "--api-key", value}, "command": []any{"sh", "-c", "login --password " + value},
				"env": []any{map[string]any{"name": "DB_PASSWORD", "value": value}},
			}}, "spec", "containers"),
			field("password: "+value, dataField, "app.yaml"), field(value, dataField, "client-token"),
			field("https://user:"+value+"@host/", dataField, "url"), field("Bearer eyJhbGciOiJI.eyJzdWIiOiIx."+value, dataField, "header"))
	}
	r := scoped(t)
	r.Listed(shop, items(secret(nameS, v1, planted+"-1"), workload(v1, planted+"-1")), v1, at(one))
	r.Event(shop, watch.Modified, secret(nameS, v2, planted+"-2"), at(two))
	r.Event(shop, watch.Modified, workload(v2, planted+"-2"), at(two))
	r.Event(shop, watch.Added, secret("t", "3", planted+"-3"), at(three))
	r.Event(shop, watch.Deleted, secret(nameS, "4", planted+"-2"), at(four))
	r.Resumed(shop, "9", at(five))
	r.Listed(shop, items(secret(nameS, "5", planted+"-5")), "5", at(six))
	r.Flush(t.Context(), &r.to)
	all := strings.Join(r.to.entries, "\n")
	if strings.Contains(all, planted) {
		t.Errorf("a secret value was recorded:\n%s", all)
	}
	changes := none
	for _, rec := range r.take() {
		if rec.Write != nil {
			changes += len(rec.Write.Changes)
		}
	}
	if changes < ten {
		t.Errorf("%d changes recorded: the secrets were left out with the changes that hold them", changes)
	}
}
