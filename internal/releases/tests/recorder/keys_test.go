package recorder

import (
	"strconv"
	"sync"
	"testing"

	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

const burst = 200

type keySet struct {
	hash   []byte
	values *releases.Keys
}

func newKeySet(t *testing.T) keySet {
	t.Helper()
	hash, err := releases.LoadHashKey(releases.NewKey())
	if err != nil {
		t.Fatal(err)
	}
	values, err := releases.LoadKeys(releases.NewKey(), "")
	if err != nil {
		t.Fatal(err)
	}
	return keySet{hash: hash, values: values}
}

// made checks that a write of the one field was made with this set alone: hidden path, fingerprint, key ID and values.
func (k *keySet) made(t *testing.T, rec *releases.Record, now *unstructured.Unstructured) {
	t.Helper()
	w := rec.Write
	if rec.HashKeyID != releases.HashKeyID(k.hash) || w.Fingerprint != releases.Fingerprint(k.hash, now) {
		t.Errorf("version %s: the fingerprint is not made with its key", w.Version)
	}
	if len(w.Changes) != one || w.Changes[none].Path != releases.HideKey(k.hash, dataField)+"."+releases.HideKey(k.hash, mode) {
		t.Errorf("version %s: got the changes %+v, want the one field", w.Version, w.Changes)
	}
	sealed := rec.Sealed()
	if len(sealed) != three {
		t.Errorf("version %s: %d values, want the old, the new and the name", w.Version, len(sealed))
	}
	for i := range sealed {
		if _, err := k.values.Open(&sealed[i]); err != nil {
			t.Errorf("version %s: the %s side: %v", w.Version, sealed[i].Side, err)
		}
	}
}

func TestAWriteUnderWayKeepsItsKeys(t *testing.T) {
	first, second := newKeySet(t), newKeySet(t)
	r := replica(t)
	r.SetKeys(first.hash, first.values)
	r.onApps = func() { r.SetKeys(second.hash, second.values) }
	r.Event(config, watch.Modified, settings(v2), at(one))
	r.Event(config, watch.Modified, settings(v3), at(two))
	same := settings(v3)
	same.SetResourceVersion(v4)
	r.Event(config, watch.Modified, same, at(three))
	recs := r.take()
	first.made(t, &recs[none], settings(v2))
	second.made(t, &recs[one], settings(v3))
	if w := recs[two].Write; !w.VersionOnly || len(w.Changes) != none {
		t.Errorf("only the version moved after the swap: got %+v", w)
	}
}

func TestKeysSwappedInABurst(t *testing.T) {
	sets := []keySet{newKeySet(t), newKeySet(t)}
	byID := map[string]*keySet{}
	for i := range sets {
		byID[releases.HashKeyID(sets[i].hash)] = &sets[i]
	}
	r := replica(t)
	r.SetKeys(sets[none].hash, sets[none].values)
	streams := []kinformers.Stream{config, {Resource: config.Resource, Namespace: bankNS}}
	r.Listed(streams[one], items(settings(v1)), v1, at(none))
	r.take()

	stop := make(chan struct{})
	var swaps, writes sync.WaitGroup
	swaps.Go(func() {
		for i := none; ; i++ {
			select {
			case <-stop:
				return
			default:
				set := sets[i%len(sets)]
				r.SetKeys(set.hash, set.values)
			}
		}
	})
	for _, stream := range streams {
		writes.Go(func() {
			for i := range burst {
				r.Event(stream, watch.Modified, settings(strconv.Itoa(i+two)), at(one))
			}
		})
	}
	writes.Wait()
	close(stop)
	swaps.Wait()

	recs := r.take()
	if len(recs) != burst*len(streams) {
		t.Fatalf("%d records, want %d", len(recs), burst*len(streams))
	}
	for i := range recs {
		set := byID[recs[i].HashKeyID]
		if set == nil {
			t.Fatalf("record %d names an unknown key", i)
		}
		set.made(t, &recs[i], settings(recs[i].Write.Version))
	}
}
