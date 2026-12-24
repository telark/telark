package recorder

import (
	"fmt"
	"testing"

	"github.com/telark/telark/internal/releases"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

func TestStreamFromListToRelist(t *testing.T) {
	r := scoped(t)
	r.Listed(shop, items(object("b", v2), object(nameA, v1)), v5, at(one))
	recs := r.is("open shop/deployments.apps start a@1 b@2")
	first := recs[none]
	if o := first.Objects[none]; !first.Last || o.UID != "uid-a" || o.Fingerprint == "" || first.Producer != "replica/1" || first.Seq != two {
		t.Errorf("open record %+v", first)
	}
	r.Resumed(shop, v5, at(two))
	r.is()
	r.Event(shop, watch.Added, object("c", "6"), at(three))
	r.Event(shop, watch.Modified, object(nameA, "7"), at(four))
	r.Event(shop, watch.Modified, object(nameA, "7"), at(four))
	r.Event(shop, watch.Deleted, object("b", "8"), at(five))
	r.is("write shop/deployments.apps ADDED c >6", "write shop/deployments.apps MODIFIED a 1>7",
		"write shop/deployments.apps DELETED b 2>8")
	r.Resumed(shop, "8", at(six))
	r.Bookmark(shop, "12", at(seven))
	r.Resumed(shop, "12", at(eight))
	r.is()
	r.Resumed(shop, "20", at(nine))
	r.is("open shop/deployments.apps unexpected-resume since 7 a@7 c@6")
	r.Listed(shop, items(object(nameA, "30")), "31", at(ten))
	r.is("open shop/deployments.apps relist since 7 a@30")
}

// A deletion counts also when its event repeats the last version, and a new object under the name has no past.
func TestDeleteAndRecreate(t *testing.T) {
	r := scoped(t)
	r.Listed(shop, items(object(nameA, v1)), v1, at(one))
	r.Event(shop, watch.Deleted, object(nameA, v1), at(two))
	r.Event(shop, watch.Added, object(nameA, v3, field("new", "metadata", "uid")), at(three))
	r.Event(shop, watch.Modified, object(nameA, "4", field("newer", "metadata", "uid")), at(four))
	r.is("open shop/deployments.apps start a@1", "write shop/deployments.apps DELETED a 1>1",
		"write shop/deployments.apps ADDED a >3", "write shop/deployments.apps MODIFIED a >4")
}

func TestLongListIsSplit(t *testing.T) {
	r := scoped(t)
	list := make([]*unstructured.Unstructured, none, releases.BaselineChunk+1)
	for i := range releases.BaselineChunk + one {
		list = append(list, object(fmt.Sprintf("o-%03d", i), v1, deleting))
	}
	r.Listed(shop, list, v1, at(one))
	recs := r.take()
	if len(recs) != two || len(recs[0].Objects) != releases.BaselineChunk || recs[none].Last || len(recs[1].Objects) != one || !recs[one].Last {
		t.Fatalf("got %d records", len(recs))
	}
	if !recs[one].Objects[none].Terminating {
		t.Error("an object being deleted is not marked")
	}
}

func TestStreamsNeverListedSayNothing(t *testing.T) {
	r := scoped(t)
	r.Event(shop, watch.Added, object(nameA, v1), at(one))
	r.Bookmark(shop, v2, at(one))
	r.Resumed(shop, v3, at(one))
	r.StopNamespace(shopNS, at(one))
	r.Progress(at(two))
	r.is()
}

func TestProgressTellsOnlyWhatMoved(t *testing.T) {
	r := scoped(t)
	r.Listed(shop, nil, v1, at(one))
	r.Listed(config, nil, v1, at(two))
	r.Listed(bank, nil, v1, at(three))
	_ = r.take()
	r.Progress(at(four))
	r.is("progress bank/deployments:3 shop/configmaps:2 shop/deployments:1")
	r.Bookmark(shop, "9", at(five))
	r.Progress(at(six))
	r.is("progress shop/deployments:5")
	r.Progress(at(seven))
	r.is()
}

func TestNamespaceComesAndGoes(t *testing.T) {
	r := scoped(t)
	r.created[shopNS] = at(-1)
	r.Listed(shop, nil, v1, at(one))
	r.is("open shop/deployments.apps start")
	r.created[bankNS] = at(two)
	first := r.Namespace(bankNS)
	first.Listed(bank, nil, v1, at(three))
	r.is("open bank/deployments.apps new-namespace since 2")
	first.Bookmark(bank, v2, at(four))
	first.Stop(at(five))
	r.is("close bank/deployments.apps since 4")
	first.Listed(bank, nil, v3, at(six))
	first.Event(bank, watch.Added, object(nameA, "4"), at(six))
	r.is()
	r.Namespace(bankNS).Listed(bank, nil, v5, at(seven))
	r.is("open bank/deployments.apps start")
	r.StopNamespace(bankNS, at(eight))
	r.created[bankNS] = at(nine)
	r.Namespace(bankNS).Listed(bank, nil, "6", at(ten))
	r.is("close bank/deployments.apps since 7", "open bank/deployments.apps new-namespace since 9")
}

func TestNothingIsRecordedBeforeTheScopeIsKnown(t *testing.T) {
	hidden := shop
	hidden.Namespace = "kube-system"
	r := newRig(t)
	r.created[bankNS] = at(one)
	r.Policy(releases.Policy{Name: "pairing", Present: true}, at(one))
	r.Listed(shop, items(object(nameA, v1)), v1, at(one))
	r.Listed(bank, nil, v1, at(one))
	r.Listed(hidden, items(object(nameA, v1)), v1, at(one))
	r.Event(shop, watch.Modified, object(nameA, v2), at(two))
	r.Progress(at(three))
	r.is()
	r.Scope(scope, at(four))
	recs := r.is("scope", "policy", "open bank/deployments.apps new-namespace since 1", "open shop/deployments.apps start a@2")
	if recs[none].Seq != one {
		t.Errorf("the first record has number %d: the exporter would take that for a loss", recs[0].Seq)
	}
	r.Event(hidden, watch.Modified, object(nameA, v2), at(five))
	r.Listed(hidden, items(object(nameA, v3)), v3, at(five))
	r.Scope(scope, at(six))
	r.is()
	wider := releases.Scope{Resources: scope.Resources, Excluded: []string{bankNS, "kube-system"}}
	r.Scope(wider, at(seven))
	r.Event(bank, watch.Added, object(nameA, "9"), at(eight))
	r.is("scope", "policy", "close bank/deployments.apps since 1")
}

func TestStreamThatEndsUnderAWrite(t *testing.T) {
	r := scoped(t)
	r.Listed(shop, nil, v1, at(one))
	r.onApps = func() { r.StopNamespace(shopNS, at(three)) }
	r.Event(shop, watch.Added, object(nameA, v2), at(two))
	r.is("open shop/deployments.apps start", "close shop/deployments.apps since 1")
}

// A new process is a new producer: its numbers start again and its first list opens the stream.
func TestRestart(t *testing.T) {
	for range two {
		r := scoped(t)
		r.Listed(shop, items(object(nameA, v1)), v1, at(one))
		if recs := r.is("open shop/deployments.apps start a@1"); recs[none].Seq != two {
			t.Errorf("record number %d, want 2", recs[0].Seq)
		}
	}
}
