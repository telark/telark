package record

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/contract"
)

const (
	secretText = "hunter-two"
	keyBytes   = 32
	other      = "q"
)

func keyText(fill string) string {
	return base64.StdEncoding.EncodeToString([]byte(strings.Repeat(fill, keyBytes)))
}

func load(t *testing.T, current, previous string) *releases.Keys {
	t.Helper()
	keys, err := releases.LoadKeys(current, previous)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

// write is a record with one changed key, whose old side is secretText.
func write(sealing releases.Sealing) releases.Record {
	before, next := object(configMap, m{dataField: m{nameA: secretText}}), object(configMap, m{dataField: m{nameA: valueX}})
	changes, texts, _ := releases.Diff(before, next, hashKey)
	rec := releases.Record{
		Producer: "p", Seq: seven, Group: "g", Resource: "r", Namespace: "ns",
		Write: &releases.Write{Name: web, UID: "u", Version: "9", Changes: changes},
	}
	sealing.Seal(&rec, texts)
	return rec
}

func TestOpensOnlyWhereItWasSealed(t *testing.T) {
	keys := contract.Keys(t)
	rec := write(releases.Sealing{Keys: keys})
	old := rec.Sealed()[none]
	if text, err := keys.Open(&old); err != nil || text != secretText {
		t.Fatalf("got %q, %v", text, err)
	}
	flip := func(s *releases.Sealed) {
		raw, _ := base64.StdEncoding.DecodeString(s.Data)
		raw[len(raw)/two] ^= one
		s.Data = base64.StdEncoding.EncodeToString(raw)
	}
	for name, tc := range map[string]struct {
		change func(*releases.Sealed)
		want   error
	}{
		"another producer":  {func(s *releases.Sealed) { s.Producer = other }, releases.ErrNotOpened},
		"another record":    {func(s *releases.Sealed) { s.Seq++ }, releases.ErrNotOpened},
		"another group":     {func(s *releases.Sealed) { s.Group = "h" }, releases.ErrNotOpened},
		"another resource":  {func(s *releases.Sealed) { s.Resource = other }, releases.ErrNotOpened},
		"another namespace": {func(s *releases.Sealed) { s.Namespace = other }, releases.ErrNotOpened},
		"another object":    {func(s *releases.Sealed) { s.Name = other }, releases.ErrNotOpened},
		"another UID":       {func(s *releases.Sealed) { s.UID = other }, releases.ErrNotOpened},
		"another version":   {func(s *releases.Sealed) { s.Version = "8" }, releases.ErrNotOpened},
		"another field":     {func(s *releases.Sealed) { s.Path += "b" }, releases.ErrNotOpened},
		"the other side":    {func(s *releases.Sealed) { s.Side = releases.SideNew }, releases.ErrNotOpened},
		"shifted text":      {func(s *releases.Sealed) { s.Producer, s.Group = "pg", "" }, releases.ErrNotOpened},
		"another contract":  {func(s *releases.Sealed) { s.Contract++ }, releases.ErrContract},
		"another hash":      {func(s *releases.Sealed) { s.Hash = strings.Repeat("0", len(s.Hash)) }, releases.ErrNotOpened},
		"a flipped bit":     {flip, releases.ErrNotOpened},
		"cut short":         {func(s *releases.Sealed) { s.Data = "" }, releases.ErrNotOpened},
		"no base64":         {func(s *releases.Sealed) { s.Data = "!" }, releases.ErrNotOpened},
		"an unknown key":    {func(s *releases.Sealed) { s.KeyID = "other" }, releases.ErrKeyUnknown},
	} {
		moved := old
		tc.change(&moved)
		if text, err := keys.Open(&moved); !errors.Is(err, tc.want) || text != "" {
			t.Errorf("%s: got %q, %v, want %v", name, text, err, tc.want)
		}
	}
	if _, err := (*releases.Keys)(nil).Open(&old); !errors.Is(err, releases.ErrKeyUnknown) {
		t.Errorf("without keys: %v", err)
	}
}

func TestOneTextSealedTwiceLooksDifferent(t *testing.T) {
	sealing := releases.Sealing{Keys: contract.Keys(t)}
	a, b := write(sealing), write(sealing)
	if a.Values[none].Hash == b.Values[none].Hash || a.Values[none].Data == b.Values[none].Data {
		t.Error("two copies share a hash or a box, so erasing one leaves the other to confirm a guess")
	}
}

func TestRotation(t *testing.T) {
	before, after := load(t, keyText(nameA), ""), load(t, keyText(nameB), " "+keyText("c")+"\n"+keyText(nameA))
	was, is := write(releases.Sealing{Keys: before}), write(releases.Sealing{Keys: after})
	if text, err := after.Open(&was.Sealed()[none]); err != nil || text != secretText {
		t.Errorf("a value from before the rotation: %q, %v", text, err)
	}
	if text, err := after.Open(&is.Sealed()[none]); err != nil || text != secretText {
		t.Errorf("a value from after the rotation: %q, %v", text, err)
	}
	if _, err := before.Open(&is.Sealed()[none]); !errors.Is(err, releases.ErrKeyUnknown) {
		t.Errorf("the new key was not used: %v", err)
	}
}

func TestLoadKeysRefuses(t *testing.T) {
	good := keyText(nameA)
	for name, tc := range map[string]struct {
		current, previous, hashing string
		want                       error
	}{
		"no key":                {"", good, "", releases.ErrNoKey},
		"blank":                 {" \n", "", "", releases.ErrNoKey},
		"no base64":             {"not base64!", "", "", releases.ErrKeyFormat},
		"too short":             {base64.StdEncoding.EncodeToString([]byte("short")), "", "", releases.ErrKeyFormat},
		"a bad older key":       {good, "c2hvcnQ=", "", releases.ErrKeyFormat},
		"the hashing key":       {good, "", good + "\n", releases.ErrKeyShared},
		"its bytes":             {good, "", strings.Repeat(nameA, keyBytes), releases.ErrKeyShared},
		"an older one is it":    {keyText(nameB), good, good, releases.ErrKeyShared},
		"a hashing key not set": {good, "", "", nil},
	} {
		keys, err := releases.LoadKeys(tc.current, tc.previous, tc.hashing)
		if !errors.Is(err, tc.want) || (keys == nil) != (tc.want != nil) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
}

func TestIDsNameTheKeysThatOpenValues(t *testing.T) {
	keys, err := releases.LoadKeys(keyText(nameA), keyText(nameB))
	if err != nil {
		t.Fatal(err)
	}
	ids := keys.IDs()
	if len(ids) != two || !slices.Contains(ids, keys.ID()) || !keys.Holds(ids[none]) || !keys.Holds(ids[one]) || ids[none] == ids[one] {
		t.Errorf("IDs = %q, want those of the current and the older key", ids)
	}
}

func TestValueNotStoredSaysWhy(t *testing.T) {
	keys := contract.Keys(t)
	for name, tc := range map[string]struct {
		sealing releases.Sealing
		want    string
	}{
		"storage off":         {releases.Sealing{Keys: keys, Off: true}, "change data.a <off>><off>"},
		"no key":              {releases.Sealing{}, "change <no-key> <no-key>><no-key>"},
		"off without a key":   {releases.Sealing{Off: true}, "change <no-key> <off>><off>"},
		"sealing that failed": {releases.Sealing{Keys: &releases.Keys{}}, "change <failed> <failed>><failed>"},
	} {
		rec := write(tc.sealing)
		got := contract.Readable(t, keys, rec.Write.Changes, rec.Sealed())
		if !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}

func TestSealedLeavesOutWhatNoChangeNames(t *testing.T) {
	rec := write(releases.Sealing{Keys: contract.Keys(t)})
	rec.Values = append(rec.Values, releases.Value{Hash: "stray"}, releases.Value{})
	if got := rec.Sealed(); len(got) != three {
		t.Errorf("%d values, want the old one, the new one and the name", len(got))
	}
	if got := (&releases.Record{Values: rec.Values}).Sealed(); got != nil {
		t.Errorf("a record without a write has %d values", len(got))
	}
}

func TestNothingPlainIsPrinted(t *testing.T) {
	_, texts, _ := releases.Diff(object(configMap, m{}), object(configMap, m{dataField: m{nameA: secretText}}), hashKey)
	keys := load(t, keyText(nameA), "")
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x"} {
		got := fmt.Sprintf(verb+verb+verb, texts, keys, releases.Sealing{Keys: keys})
		for _, trace := range []string{secretText, "97 97", "6161", "0x61, 0x61"} {
			if strings.Contains(got, trace) {
				t.Errorf("%s prints a text or a key", verb)
			}
		}
	}
}
