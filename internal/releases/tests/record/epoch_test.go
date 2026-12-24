package record

import (
	"errors"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/x-ware/authz"
)

const epochKey = "signing"

func TestNextEpochIsNeverUsedAgain(t *testing.T) {
	now := time.UnixMilli(hundred)
	for name, tc := range map[string]struct {
		now  time.Time
		used []uint64
		want uint64
	}{
		"the first":                      {now: now, want: hundred},
		"a ledger that forgot":           {now: now, used: []uint64{none, ten}, want: hundred},
		"a clock set back":               {now: now, used: []uint64{ten, year}, want: year + one},
		"a clock from before the epochs": {now: time.UnixMilli(-hundred), want: one},
	} {
		if got := releases.NextEpoch(tc.now, tc.used...); got != tc.want {
			t.Errorf("%s: %d, want %d", name, got, tc.want)
		}
	}
}

func TestEpochOnTheWire(t *testing.T) {
	entry, err := releases.EncodeEpoch(epochKey, year)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := releases.DecodeEpoch(epochKey, entry); err != nil || got != year {
		t.Errorf("got %d, %v", got, err)
	}
	if _, err := releases.EncodeEpoch("", year); !errors.Is(err, releases.ErrUnsigned) {
		t.Errorf("without a key: %v", err)
	}
	other, _ := authz.SignRedisEntry(epochKey, releases.Stream, "2026")
	words, _ := authz.SignRedisEntry(epochKey, releases.EpochKey, "soon")
	for name, tc := range map[string]struct {
		key, entry string
		want       error
	}{
		"another key":         {"other", entry, releases.ErrUnsigned},
		"nothing":             {epochKey, "", releases.ErrUnsigned},
		"signed for a stream": {epochKey, other, releases.ErrUnsigned},
		"not a number":        {epochKey, words, releases.ErrMalformed},
	} {
		if got, err := releases.DecodeEpoch(tc.key, tc.entry); got != none || !errors.Is(err, tc.want) {
			t.Errorf("%s: got %d, %v", name, got, err)
		}
	}
}

func TestKeyIDs(t *testing.T) {
	first, second, third := releases.NewKey(), releases.NewKey(), releases.NewKey()
	before, rotated, replaced := load(t, first, ""), load(t, second, first), load(t, third, "")
	if first == second || before.ID() == rotated.ID() || before.ID() != load(t, first, "").ID() {
		t.Error("an ID does not follow its key")
	}
	if !before.Holds(before.ID()) || !rotated.Holds(before.ID()) || replaced.Holds(before.ID()) {
		t.Error("a rotation and a replaced key look the same")
	}
}

func TestLoadHashKey(t *testing.T) {
	first, second := releases.NewKey(), releases.NewKey()
	hash, err := releases.LoadHashKey(" "+first+"\n", second)
	if err != nil || releases.HashKeyID(hash) == releases.HashKeyID([]byte(second)) || releases.HashKeyID(hash) == load(t, first, "").ID() {
		t.Errorf("hashing key: %v", err)
	}
	for text, want := range map[string]error{"": releases.ErrNoKey, valueX: releases.ErrKeyFormat, second: releases.ErrKeyShared} {
		if got, err := releases.LoadHashKey(text, second); got != nil || !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
	}
}
