package recorder

import (
	"context"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
	"github.com/telark/telark/internal/releases/tests/contract"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

const (
	before = 500
	erased = 600
	grace  = 60
	soon   = 30
	mode   = "mode"
	v4     = "4"
)

// replica is one discovery pod with values, watching the config maps of a namespace.
func replica(t *testing.T) *rig {
	r := newRig(t)
	r.SetKeys([]byte(contract.HashKey), contract.Keys(t))
	r.Scope(scope, at(none))
	r.Listed(config, []*unstructured.Unstructured{settings(v1)}, v1, at(none))
	r.take()
	return r
}

func settings(version string) *unstructured.Unstructured {
	return object("c", version, func(u *unstructured.Unstructured) {
		u.SetKind("ConfigMap")
		u.Object[dataField] = map[string]any{mode: "text " + version}
	})
}

// kept records one more write and says whether an erase of the whole object at the epoch leaves its new value.
func (r *rig) kept(version string, second int, epoch uint64) bool {
	r.t.Helper()
	r.Event(config, watch.Modified, settings(version), at(second))
	marker := releases.Marker{Resource: config.Resource.Resource, Namespace: shopNS, Name: "c", Epoch: epoch}
	recs := r.take()
	for _, sealed := range recs[len(recs)-one].Sealed() {
		covered := marker.Covers(&sealed.Place)
		if sealed.Side != releases.SideNew && !covered {
			r.t.Errorf("the %s side was kept", sealed.Side)
		}
		if sealed.Side == releases.SideNew {
			return !covered
		}
	}
	r.t.Fatal("no new value was recorded")
	return false
}

func (r *rig) want(what string, kept, want bool) {
	r.t.Helper()
	if kept != want {
		r.t.Errorf("%s: kept %v, want %v", what, kept, want)
	}
}

func TestEraseTakesWhatWasWrittenBeforeIt(t *testing.T) {
	r := replica(t)
	r.SetEpoch(before, at(none))
	r.Bookmark(config, v1, at(grace))
	r.want("before the erase", r.kept(v2, grace+one, erased), false)
	r.want("against the erase before", r.kept(v3, grace+one, before), true)

	r.SetEpoch(erased, at(two*grace))
	r.want("written before the erase, seen after it", r.kept(v4, two*grace+one, erased), false)
	r.Bookmark(config, v4, at(two*grace+soon))
	r.want("a bookmark that can be as late as the write", r.kept(v5, two*grace+soon, erased), false)
	r.Bookmark(config, v5, at(three*grace))
	r.want("after a bookmark that proves it", r.kept("6", three*grace, erased), true)

	r.Listed(config, []*unstructured.Unstructured{settings("7")}, "7", at(three*grace))
	r.take()
	r.want("after a new list", r.kept("8", three*grace+one, erased), true)
}

// Every replica records, so a leader change moves nothing: the one that takes over has its own producer and its own epoch.
func TestEraseWithTwoReplicas(t *testing.T) {
	ahead, behind := replica(t), replica(t)
	for _, r := range []*rig{ahead, behind} {
		r.SetEpoch(before, at(none))
		r.Bookmark(config, v1, at(grace))
	}
	ahead.SetEpoch(erased, at(grace))
	ahead.Bookmark(config, v1, at(two*grace))
	ahead.want("the replica that knows", ahead.kept(v2, two*grace, erased), true)
	behind.want("the replica that does not know yet", behind.kept(v2, two*grace, erased), false)
	behind.SetEpoch(erased, at(two*grace))
	behind.Bookmark(config, v2, at(three*grace))
	behind.want("the same one later", behind.kept(v3, three*grace, erased), true)
}

func TestEraseAcrossARestartAndAnOldValkeyFile(t *testing.T) {
	r := replica(t)
	r.SetEpoch(erased, at(none))
	r.Bookmark(config, v1, at(grace))
	r.SetEpoch(before, at(grace)) // the file came back from before the erase
	r.Bookmark(config, v1, at(three*grace))
	r.want("a replica that knew better", r.kept(v2, three*grace, erased), true)

	r = replica(t)
	r.want("just restarted", r.kept(v2, one, erased), false)
	r.SetEpoch(before, at(one))
	r.Bookmark(config, v2, at(two*grace))
	r.want("restarted on the old file", r.kept(v3, two*grace, erased), false)
	r.SetEpoch(erased, at(two*grace)) // the exporter published its epoch again
	r.Bookmark(config, v3, at(three*grace))
	r.want("once the exporter published again", r.kept(v5, three*grace, erased), true)
}

func TestRunReadsThePublishedEpoch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		entry, err := releases.EncodeEpoch(signingKey, erased)
		if err != nil {
			t.Fatal(err)
		}
		for name, tc := range map[string]struct {
			first, then string
			want        bool
		}{
			"at the start":  {entry, "", true},
			"later":         {"", entry, true},
			"none":          {"", "", false},
			"nobody signed": {"", "600", false},
		} {
			r := replica(t)
			to := &gate{epoch: tc.first}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() {
				defer close(done)
				r.Run(ctx, to)
			}()
			synctest.Wait()
			if tc.then != "" {
				to.publish(tc.then)
				time.Sleep(releases.ProgressInterval)
				synctest.Wait()
			}
			cancel()
			<-done
			r.Bookmark(config, v1, time.Now().Add(releases.EpochGrace))
			r.want(name, r.kept(v2, grace, erased), tc.want)
		}
	})
}

func TestValkeyGivesThePublishedEpoch(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = client.Close() })
	to := recorder.NewValkey(client)
	if entry, err := to.Epoch(t.Context()); entry != "" || err == nil {
		t.Errorf("nothing published: got %q, %v", entry, err)
	}
	entry, err := releases.EncodeEpoch(signingKey, erased)
	if err != nil {
		t.Fatal(err)
	}
	client.Set(t.Context(), releases.EpochKey, entry, none)
	if got, err := to.Epoch(t.Context()); err != nil || got != entry {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestKeysThatComeWhileRecording(t *testing.T) {
	r := newRig(t)
	r.Recorder = recorder.New(recorder.Options{
		Producer: "replica/2", SigningKey: signingKey, Started: start, Created: r.createdAt,
		Apps: func(*unstructured.Unstructured) []string { r.onApps(); return nil },
	})
	r.Scope(scope, at(none))
	untouched := settings(v1)
	untouched.SetName("d")
	r.Listed(config, []*unstructured.Unstructured{settings(v1), untouched}, v1, at(none))
	r.SetKeys(nil, contract.Keys(t)) // no value without the hashing key
	r.Event(config, watch.Modified, settings(v2), at(one))
	r.onApps = func() { r.SetKeys([]byte(contract.HashKey), contract.Keys(t)) } // the keys come while a write is compared
	r.Event(config, watch.Modified, settings(v3), at(two))
	r.onApps = func() {}
	r.Event(config, watch.Modified, settings(v4), at(three))
	r.Resumed(config, v5, at(four))

	id := releases.HashKeyID([]byte(contract.HashKey))
	recs := r.take()
	ids, values := make([]string, none, len(recs)), make([]int, none, len(recs))
	for i := range recs {
		ids, values = append(ids, recs[i].HashKeyID), append(values, len(recs[i].Values))
	}
	if !slices.Equal(ids, []string{"", "", "", "", id, id}) || !slices.Equal(values, []int{none, none, none, none, three, none}) {
		t.Errorf("got the hashing keys %q and %v values", ids, values)
	}
	for i, u := range []*unstructured.Unstructured{settings(v4), untouched} {
		if got, want := recs[five].Objects[i].Fingerprint, releases.Fingerprint([]byte(contract.HashKey), u); got != want {
			t.Errorf("fingerprint %d in the open record is not made with its key", i)
		}
	}
	if first := recs[one].Objects[none].Fingerprint; first == "" || first == releases.Fingerprint(nil, settings(v1)) {
		t.Error("the fingerprint without an installed key can be guessed")
	}
}
