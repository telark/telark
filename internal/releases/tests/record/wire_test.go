package record

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/x-ware/authz"
)

const key = "signing-key"

func TestWireRoundTrip(t *testing.T) {
	at := time.Date(year, one, two, three, four, five, seven, time.UTC)
	rec := releases.Record{
		Kind: releases.KindWrite, Producer: "p", Seq: seven, At: at, Group: "apps", Resource: "deployments", Namespace: "shop",
		Write: &releases.Write{
			Name: web, UID: "u", Version: v2, Previous: "1", Event: releases.EventModified, Created: at, Apps: []string{web},
			Managers: []releases.Manager{{Name: "kubectl", Operation: "Apply", Time: at, Bumped: true}},
			Changes:  []releases.Change{{Path: "spec.replicas", Op: releases.OpChange, Old: nameA, New: "b"}},
		},
		Values: []releases.Value{{Hash: nameA, KeyID: "k", Data: "1"}},
	}
	entry, err := releases.Encode(key, rec)
	if err != nil {
		t.Fatal(err)
	}
	rec.Contract = releases.Contract
	got, err := releases.Decode(key, entry)
	if err != nil || !reflect.DeepEqual(got, rec) {
		t.Errorf("got %+v, %v\nwant %+v", got, err, rec)
	}
}

func TestDecodeRefusesWhatIsNotSignedForTheStream(t *testing.T) {
	entry, err := releases.Encode(key, releases.Record{Kind: releases.KindProgress})
	if err != nil {
		t.Fatal(err)
	}
	other, _ := authz.SignRedisEntry(key, "apps:updates", `{"k":"progress"}`)
	for name, tc := range map[string][two]string{
		"another key":    {"other", entry},
		"no key":         {"", entry},
		"changed":        {key, strings.Replace(entry, "progress", "loss", one)},
		"another stream": {key, other},
		"plain":          {key, `{"k":"progress"}`},
	} {
		if _, err := releases.Decode(tc[0], tc[1]); !errors.Is(err, releases.ErrUnsigned) {
			t.Errorf("%s: %v, want %v", name, err, releases.ErrUnsigned)
		}
	}
	broken, _ := authz.SignRedisEntry(key, releases.Stream, "{")
	if _, err := releases.Decode(key, broken); !errors.Is(err, releases.ErrMalformed) {
		t.Errorf("signed text that is no record: %v", err)
	}
	broken, _ = authz.SignRedisEntry(key, releases.Stream, `{"cv":1,"k":7}`)
	if _, err := releases.Decode(key, broken); !errors.Is(err, releases.ErrMalformed) {
		t.Errorf("a record with a field of another type: %v", err)
	}
}

func TestEncodeLimits(t *testing.T) {
	long := strings.Repeat("x", releases.MaxRecordBytes)
	changes := []releases.Change{{Path: nameA, New: "h"}, {Path: nameB, NoOld: releases.WhyOff}}
	write := &releases.Write{Name: web, Version: v2, Fingerprint: valueX, Changes: changes}
	entry, err := releases.Encode(key, releases.Record{Write: write, Values: []releases.Value{{Data: long}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := releases.Decode(key, entry)
	want := []releases.Change{{Path: nameA, NoNew: releases.WhyTooLarge}, {Path: nameB, NoOld: releases.WhyOff}}
	if err != nil || got.Write.Truncated || got.Values != nil || !reflect.DeepEqual(got.Write.Changes, want) {
		t.Errorf("got %+v, %v, want the changes without values", got, err)
	}
	if write.Changes[none].New != "h" {
		t.Error("the caller's changes were changed")
	}
}

func TestEncodeDropsChangesOverTheLimit(t *testing.T) {
	long := strings.Repeat("x", releases.MaxRecordBytes)
	write := &releases.Write{Name: web, Version: v2, Fingerprint: valueX, Changes: []releases.Change{{Path: long}}}
	entry, err := releases.Encode(key, releases.Record{Write: write})
	if err != nil {
		t.Fatal(err)
	}
	got, err := releases.Decode(key, entry)
	if err != nil || !got.Write.Truncated || got.Write.Changes != nil || got.Write.Fingerprint != valueX {
		t.Errorf("got %+v, %v, want the write without changes", got, err)
	}
	if write.Truncated || write.Changes == nil {
		t.Error("the caller's write was changed")
	}
	if _, err := releases.Encode(key, releases.Record{Reason: long}); !errors.Is(err, releases.ErrTooLarge) ||
		!strings.HasSuffix(err.Error(), fmt.Sprintf(" bytes, limit %d", releases.MaxRecordBytes)) {
		t.Errorf("a record over the limit: %v, want %v with the size and the limit", err, releases.ErrTooLarge)
	}
	if _, err := releases.Encode("", releases.Record{}); !errors.Is(err, releases.ErrUnsigned) {
		t.Errorf("a record without a key: %v, want %v", err, releases.ErrUnsigned)
	}
	if _, err := releases.Encode(key, releases.Record{At: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)}); err == nil {
		t.Error("a time JSON cannot hold was encoded")
	}
}

// Records from before the contract held plain text, so nothing of their content is handed on.
func TestDecodeRefusesAnotherVersion(t *testing.T) {
	const old = `"p":"r/1","s":7,"at":"2026-01-02T03:04:05Z","g":"apps","r":"deployments","ns":"shop"`
	head := releases.Record{
		Producer: "r/1", Seq: seven, At: time.Date(year, one, two, three, four, five, none, time.UTC),
		Group: "apps", Resource: "deployments", Namespace: "shop",
	}
	for body, version := range map[string]uint64{
		`{` + old + `,"k":"write","w":{"n":"web"},"vals":[{"h":"h","k":"a2V5","d":"plain"}]}`: none,
		`{"cv":2,` + old + `,"k":7,"w":"another shape"}`:                                      two,
	} {
		entry, _ := authz.SignRedisEntry(key, releases.Stream, body)
		want := head
		want.Contract = version
		if got, err := releases.Decode(key, entry); !errors.Is(err, releases.ErrContract) || !reflect.DeepEqual(got, want) {
			t.Errorf("version %d: got %+v, %v\nwant %+v", version, got, err, want)
		}
	}
}
