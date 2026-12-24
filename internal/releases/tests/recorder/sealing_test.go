package recorder

import (
	"slices"
	"testing"
	"time"

	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
	"github.com/telark/telark/internal/releases/tests/contract"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
)

// recordCase lets a recorder see the case and gives back the write it sent, and the stream entry itself.
func recordCase(t *testing.T, c *contract.Case, keys *releases.Keys, off bool, hiding *releases.Hiding) (releases.Record, string) {
	t.Helper()
	r := recorder.New(recorder.Options{
		Producer: contract.Producer, SigningKey: signingKey, Started: start, ValuesOff: off, Hiding: hiding,
		Apps:    func(*unstructured.Unstructured) []string { return nil },
		Created: func(string) time.Time { return time.Time{} },
	})
	r.SetKeys([]byte(contract.HashKey), keys)
	stream := kinformers.Stream{Resource: schema.GroupVersionResource{Group: c.Group, Version: "v1", Resource: c.Resource}, Namespace: "shop"}
	r.Scope(scope, at(none))
	r.Listed(stream, []*unstructured.Unstructured{c.Before}, c.Before.GetResourceVersion(), at(none))
	r.Event(stream, watch.Modified, c.After, at(one))
	var to outbox
	r.Flush(t.Context(), &to)
	entry := to.entries[len(to.entries)-one]
	rec, err := releases.Decode(signingKey, entry)
	if err != nil {
		t.Fatal(err)
	}
	return rec, entry
}

func TestRecorderSealsWhatItSends(t *testing.T) {
	for _, c := range contract.Cases() {
		rec, entry := recordCase(t, &c, contract.Keys(t), false, nil)
		c.Check(t, contract.Keys(t), rec.Write.Changes, rec.Sealed())
		contract.NoMarker(t, "the stream entry", entry)
	}
}

func TestRecorderGoesOnWithoutValues(t *testing.T) {
	configMap := contract.Cases()[none]
	hidden, err := releases.NewHiding([]string{"mode"}, []string{"^b$"})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		keys   *releases.Keys
		off    bool
		hiding *releases.Hiding
		want   []string
	}{
		"no key": {want: []string{
			"change <no-key> <no-key>><no-key>", "change <no-key> <secret>><secret>", "add <no-key> ><no-key>",
		}},
		"storage off": {keys: contract.Keys(t), off: true, want: []string{
			"change data.mode <off>><off>", "change data.password <secret>><secret>", "add data." + contract.Markers()[one] + " ><off>",
		}},
		"hidden by the user": {keys: contract.Keys(t), hiding: hidden, want: []string{
			"change data.mode <secret>><secret>", "change data.password <secret>><secret>",
			"add data." + contract.Markers()[one] + " >" + contract.Markers()[none],
		}},
	} {
		rec, entry := recordCase(t, &configMap, tc.keys, tc.off, tc.hiding)
		if got := contract.Readable(t, contract.Keys(t), rec.Write.Changes, rec.Sealed()); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
		contract.NoMarker(t, name, entry)
	}
}
