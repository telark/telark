package keys_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
)

const (
	hashPlace = "the features.releases.keys.fingerprint.existingSecret Secret"
	validKey  = "Put a valid key there, or restore this Secret from your backup. " + reload
	grace     = 5 * time.Minute
	until     = " Until then Telark keeps recording changes, without their values."
)

// ago is a time before now, as of a record that waited in the stream.
func ago(d time.Duration) time.Time { return time.Now().Add(-d) }

func (w *world) wrote(err error, want string) {
	w.t.Helper()
	if err == nil || err.Error() != want {
		w.t.Errorf("error = %v\nwant    %s", err, want)
	}
}

func TestDiscoveryWithoutTheHashingKey(t *testing.T) {
	for name, tc := range map[string]struct {
		own, fresh  bool
		state, text string
	}{
		"own Secret, never seen": {true, true, keys.StateMissing, "Discovery has no fingerprint key: " + hashPlace +
			` does not exist or has no valid key in "current". ` + validKey + " Problem since at least 2000-01-01 00:00:50 UTC." + until},
		"own Secret, known": {true, false, keys.StateMissing, "Discovery has no fingerprint key: " + hashPlace +
			" must have the key with the ID %s. " + restore + " Problem since 2000-01-01 00:00:50 UTC. " + noBackup + until},
		"Secret of Telark": {false, false, keys.StateStale, "Discovery has no fingerprint key, but the " + hashName +
			" Secret has the right one (ID %s). The log of discovery says why. " + reload + " Problem since 2000-01-01 00:00:50 UTC." + until},
	} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(w *world) {
				right := w.current(hashName)
				if tc.own {
					w.cfg.HashSecret = noText
				}
				if tc.fresh {
					w.cfg.Dir = filepath.Join(t.TempDir(), "keys")
				}
				w.started()
				if !tc.fresh {
					w.must(w.allowed(right))
				}
				want := strings.ReplaceAll(tc.text, "%s", w.hashID(right))
				time.Sleep(time.Minute)
				w.wrote(w.record(noText, noText, ago(10*time.Second)), want)
				w.wrote(w.record(noText, noText, time.Now()), want)
				w.wrote(w.restart(), want)
				time.Sleep(time.Minute)
				w.must(w.allowed(right))
				time.Sleep(time.Second)
				w.must(w.allowed(right))
				w.must(w.later())
				exact := "~"
				if !tc.fresh {
					exact = noText
				}
				w.pending("fingerprint " + tc.state + " " + exact + "50s-2m0s")
			})
		})
	}
}

func TestDiscoveryWithoutTheValueKey(t *testing.T) {
	inBubble(t, func(w *world) {
		hash := w.hashID(w.current(hashName))
		time.Sleep(time.Minute)
		want := "Discovery has no value key, but the " + valueName + " Secret has the right one (ID " + w.valueID(w.current(valueName)) +
			"). The log of discovery says why. " + reload + " Problem since 2000-01-01 00:01:00 UTC." + until
		w.wrote(w.record(hash, noText, time.Now()), want)
		w.wrote(w.restart(), want)
		w.must(w.allowed(w.current(hashName)))
		w.must(w.later())
		w.pending("value stale 1m0s-1m0s")
	})
}

// With the storage of values off, only the names of hidden fields are sealed.
func TestValuesThatAreOffAreNoProblem(t *testing.T) {
	inBubble(t, func(w *world) {
		off := releases.Change{NoOld: releases.WhyOff, NoNew: releases.WhyOff, NoName: releases.WhyNoKey}
		for _, rec := range []releases.Record{{Kind: releases.KindOpen}, {Write: &releases.Write{Changes: []releases.Change{off}}}} {
			w.must(w.keeper.Allow(t.Context(), &rec, nil))
		}
		w.must(w.later())
		w.pending()
	})
}

func TestAReplacedValueKeyIsNoticedWithItsFirstValue(t *testing.T) {
	inBubble(t, func(w *world) {
		right, other := w.current(valueName), releases.NewKey()
		hash, wrong := w.hashID(w.current(hashName)), w.valueID(other)
		time.Sleep(time.Minute)
		w.set(valueName, other, noText)
		w.refused(w.record(hash, wrong, ago(time.Second)), keys.StateDifferent, wrong, "Problem since 2000-01-01 00:00:59 UTC.")
		w.set(valueName, right, noText)
		w.must(w.later())
		w.pending("value different 59s-2m0s")
		// Discovery is the last to have the right key back.
		time.Sleep(time.Second)
		if err := w.record(hash, wrong, time.Now()); err == nil || !strings.Contains(err.Error(), "Discovery uses another value key (ID "+wrong) {
			t.Errorf("error = %v, want one about discovery", err)
		}
		time.Sleep(time.Second)
		w.must(w.allowed(w.current(hashName)))
		w.must(w.later())
		w.pending("value different 59s-2m0s", "value stale 2m1s-2m2s")
	})
}

// owned is an exporter whose value key is the user's own, mounted from a file that can be older than that of discovery.
func owned(t *testing.T, test func(w *world, hash, right, other string)) {
	inBubble(t, func(w *world) {
		w.cfg.ValueSecret = noText
		right := w.current(valueName)
		w.mount(right, noText)
		w.started()
		time.Sleep(time.Minute)
		test(w, w.hashID(w.current(hashName)), right, releases.NewKey())
	})
}

func TestARotationTheExporterIsBehindWithIsNoPeriod(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		w.must(w.record(hash, w.valueID(other), time.Now()))
		w.must(w.later())
		w.must(w.restart())
		w.must(w.record(hash, w.valueID(other), time.Now()))
		w.mount(other, right)
		w.must(w.later())
		time.Sleep(grace)
		w.must(w.later())
		w.pending()
		if raw, err := os.ReadFile(filepath.Join(w.cfg.Dir, periodsFile)); err != nil || strings.TrimSpace(string(raw)) != "[]" {
			t.Errorf("the volume still has %s, %v", raw, err)
		}
		// Known at once: the mount has it by the time its first value comes.
		third := releases.NewKey()
		w.mount(third, other)
		w.must(w.record(hash, w.valueID(third), time.Now()))
		w.must(w.record(hash, w.valueID(other), time.Now()))
	})
}

func TestAKeyRefusedLaterCoversItsFirstValue(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		w.must(w.record(hash, w.valueID(other), time.Now()))
		w.must(w.record(hash, w.valueID(other), ago(time.Second)))
		w.pending()
		w.must(w.restart())
		w.mount(other, noText)
		w.refused(w.later(), keys.StateDifferent, "Problem since 2000-01-01 00:00:59 UTC.")
		found := w.pending("value different 59s-")
		w.refused(w.restart(), keys.StateDifferent)
		if again := w.pending("value different 59s-"); again[none].ID != found[none].ID {
			t.Errorf("ID = %q, then %q", found[none].ID, again[none].ID)
		}
		w.mount(right, noText)
		w.must(w.restart())
		w.pending("value different 59s-2m0s")
	})
}

func TestAKeyTheExporterNeverSees(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		wrong := w.valueID(other)
		w.must(w.record(hash, wrong, time.Now()))
		time.Sleep(time.Second)
		w.must(w.allowed(w.current(hashName)))
		w.must(w.later())
		w.must(w.record(hash, wrong, time.Now()))
		w.must(w.allowed(w.current(hashName)))
		w.must(w.later())
		w.pending()
		time.Sleep(grace)
		w.must(w.later())
		w.pending("value stale 1m0s-2m1s")
	})
}

func TestAKeyThatStaysUnknownIsAProblemButItsValuesAreKept(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		wrong := w.valueID(other)
		w.must(w.record(hash, wrong, time.Now()))
		time.Sleep(grace)
		want := "Discovery uses another value key (ID " + wrong + ") than the " + ownValue + " Secret has (ID " + w.valueID(right) + "). " +
			reload + " Problem since 2000-01-01 00:01:00 UTC." + until
		w.says(want)
		w.must(w.record(hash, wrong, time.Now()))
		w.wrote(w.restart(), want)
		w.pending("value stale 1m0s-")
		w.mount(other, right)
		w.must(w.later())
		w.pending("value stale 1m0s-7m0s")
	})
}

func TestAnUnknownKeyIsCheckedOnce(t *testing.T) {
	inBubble(t, func(w *world) {
		hash, other := w.hashID(w.current(hashName)), w.valueID(releases.NewKey())
		w.client.ClearActions()
		for range tries {
			w.must(w.record(hash, other, time.Now()))
		}
		if n := len(w.client.Actions()); n != two {
			t.Errorf("reads = %d, want one check of both Secrets", n)
		}
	})
}

func TestAPeriodCoversWhatWaitedInTheStream(t *testing.T) {
	inBubble(t, func(w *world) {
		w.remove(hashName)
		w.refused(w.later(), keys.StateMissing)
		if w.record("any", w.knownValue(), ago(30*time.Second)) == nil {
			t.Error("the value is stored")
		}
		w.refused(w.restart(), keys.StateMissing, "Problem since 2000-01-01 00:00:30 UTC.")
	})
}

func TestAnUnknownKeyBeforeTheSecretIsLost(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		w.must(w.record(hash, w.valueID(other), time.Now()))
		w.mount(noText, noText)
		w.refused(w.later(), keys.StateMissing)
		w.mount(other, noText)
		w.refused(w.later(), keys.StateDifferent)
		w.pending("value stale 1m0s-2m0s", "value different 2m0s-")
	})
}
