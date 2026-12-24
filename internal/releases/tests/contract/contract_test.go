package contract

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/telark/telark/internal/releases"
)

// The stream contract both services build on: diff, seal, encode, decode, store and open.
func TestRoundTrip(t *testing.T) {
	keys := Keys(t)
	for i, c := range Cases() {
		rec := c.Record(uint64(i)+1, releases.Sealing{Keys: keys})
		entry, err := releases.Encode(SigningKey, rec)
		if err != nil {
			t.Fatal(err)
		}
		NoMarker(t, "the entry", entry)
		NoMarker(t, "a log line", fmt.Sprintf("%+v %#v", rec, *rec.Write))
		got, err := releases.Decode(SigningKey, entry)
		if err != nil {
			t.Fatal(err)
		}
		stored, err := json.Marshal(got.Sealed())
		if err != nil {
			t.Fatal(err)
		}
		NoMarker(t, "the value store", string(stored))
		var sealed []releases.Sealed
		if err := json.Unmarshal(stored, &sealed); err != nil || len(sealed) != len(got.Values) {
			t.Fatalf("%d of %d values stored, %v", len(sealed), len(got.Values), err)
		}
		c.Check(t, keys, got.Write.Changes, sealed)
	}
}
