package keys_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
)

const periodsFile = "release-key-periods.json"

// began is when the clock of a synctest bubble starts.
var began = time.Date(2000, time.January, 1, 0, 0, 0, 0, time.UTC)

// inBubble runs a test whose exporter found both keys good at its start.
func inBubble(t *testing.T, test func(w *world)) {
	t.Helper()
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		w.started()
		w.must(w.allowed(w.current(hashName)))
		test(w)
	})
}

// later checks again after a minute, twice as in every minute.
func (w *world) later() error {
	time.Sleep(time.Minute)
	_ = w.keeper.Check(w.t.Context())
	return w.keeper.Check(w.t.Context())
}

// pending wants these periods for the ledger, each as "key state start-end", with "~" for a start that is not exact.
func (w *world) pending(want ...string) []keys.Period {
	w.t.Helper()
	found := w.keeper.Pending()
	got := make([]string, none, len(found))
	for i := range found {
		p := &found[i]
		text := p.Key + " " + p.State + " "
		if !p.Exact {
			text += "~"
		}
		text += p.Start.Sub(began).String() + "-"
		if !p.End.IsZero() {
			text += p.End.Sub(began).String()
		}
		got = append(got, text)
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		w.t.Errorf("pending = %q, want %q", got, want)
	}
	return found
}

func (w *world) take(periods []keys.Period) {
	w.t.Helper()
	for i := range periods {
		w.must(w.keeper.Taken(&periods[i]))
	}
}

func TestAProblemKeepsItsStartOverARestart(t *testing.T) {
	inBubble(t, func(w *world) {
		key := w.current(valueName)
		w.remove(valueName)
		w.refused(w.later(), keys.StateMissing, "Problem since 2000-01-01 00:01:00 UTC.")
		time.Sleep(time.Hour)
		w.refused(w.restart(), keys.StateMissing, "Problem since 2000-01-01 00:01:00 UTC.")
		// Another key instead of none is still the same time without values.
		w.put(valueName)
		w.set(valueName, releases.NewKey(), noText)
		w.refused(w.later(), keys.StateDifferent, "Problem since 2000-01-01 00:01:00 UTC.")
		w.pending("value different 1m0s-")
		w.set(valueName, key, noText)
		w.must(w.later())
		w.pending("value different 1m0s-1h3m0s")
	})
}

func TestTwoProblemsStartAndEndOnTheirOwn(t *testing.T) {
	inBubble(t, func(w *world) {
		value, hash := w.current(valueName), w.current(hashName)
		w.set(hashName, noText, noText)
		w.refused(w.later(), keys.StateMissing)
		w.set(valueName, noText, noText)
		w.refused(w.later(), keys.StateMissing, "Problem since 2000-01-01 00:01:00 UTC.", "Problem since 2000-01-01 00:02:00 UTC.")
		w.set(hashName, hash, noText)
		w.refused(w.later(), keys.StateMissing, "Problem since 2000-01-01 00:02:00 UTC.")
		w.pending("fingerprint missing 1m0s-3m0s", "value missing 2m0s-")
		w.set(valueName, value, noText)
		w.must(w.later())
		w.pending("fingerprint missing 1m0s-3m0s", "value missing 2m0s-4m0s")
	})
}

func TestAProblemEndsWhileTheExporterIsDown(t *testing.T) {
	inBubble(t, func(w *world) {
		key := w.current(valueName)
		w.remove(valueName)
		w.refused(w.later(), keys.StateMissing)
		w.put(valueName)
		w.set(valueName, key, noText)
		time.Sleep(time.Hour)
		w.started()
		w.pending("value missing 1m0s-1h1m0s")
	})
}

func TestAProblemFoundAtAStartIsOlderThanThat(t *testing.T) {
	inBubble(t, func(w *world) {
		w.remove(hashName)
		time.Sleep(time.Hour)
		w.refused(w.restart(), keys.StateMissing, "Problem since at least 2000-01-01 01:00:00 UTC.")
		if w.keeper.Status()[none].Exact {
			t.Error("the start is called exact")
		}
		w.pending("fingerprint missing ~1h0m0s-")
	})
}

func TestAnAPIServerThatIsDownAtAStartKeepsTheProblem(t *testing.T) {
	inBubble(t, func(w *world) {
		w.remove(valueName)
		w.refused(w.later(), keys.StateMissing)
		w.down = true
		time.Sleep(time.Minute)
		w.refused(w.restart(), keys.StateUnread, "Problem since 2000-01-01 00:01:00 UTC.")
		w.pending("value missing 1m0s-", "fingerprint unread ~2m0s-")
	})
}

func TestADamagedIDFileKeepsTheOtherTimes(t *testing.T) {
	inBubble(t, func(w *world) {
		w.remove(valueName)
		w.refused(w.later(), keys.StateMissing)
		path := filepath.Join(w.cfg.Dir, idsFile)
		w.must(os.Rename(path, path+".backup"))
		w.must(os.WriteFile(path, []byte(garbage), fileMode))
		time.Sleep(time.Minute)
		w.refused(w.restart(), keys.StateDamaged, "Problem since at least 2000-01-01 00:02:00 UTC.")
		w.pending("value missing 1m0s-", " damaged ~2m0s-")
		w.must(os.Rename(path+".backup", path))
		w.refused(w.later(), keys.StateMissing, "Problem since 2000-01-01 00:01:00 UTC.")
		w.pending("value missing 1m0s-", " damaged ~2m0s-3m0s")
	})
}

func TestDamagedTimesAreKeptAsideAndStartAgain(t *testing.T) {
	inBubble(t, func(w *world) {
		w.remove(valueName)
		w.refused(w.later(), keys.StateMissing)
		path := filepath.Join(w.cfg.Dir, periodsFile)
		w.must(os.WriteFile(path, []byte(garbage), fileMode))
		w.refused(w.restart(), keys.StateMissing, "Problem since at least 2000-01-01 00:01:00 UTC.")
		kept, err := filepath.Glob(path + ".damaged-*")
		w.must(err)
		if len(kept) != one {
			t.Fatalf("files set aside = %q, want one", kept)
		}
		if raw, err := os.ReadFile(kept[none]); err != nil || string(raw) != garbage {
			t.Errorf("the file set aside has %q, %v", raw, err)
		}
	})
}

func TestTimesOnAVolumeThatCannotBeWritten(t *testing.T) {
	inBubble(t, func(w *world) {
		w.remove(valueName)
		w.must(os.Chmod(w.cfg.Dir, readOnly))
		w.refused(w.later(), keys.StateMissing, "Problem since 2000-01-01 00:01:00 UTC.")
		w.refused(w.later(), keys.StateMissing)
		// The ledger gets nothing a restart would not know.
		w.pending()
		w.refused(w.restart(), keys.StateMissing, "Problem since at least 2000-01-01 00:02:00 UTC.")
		w.must(os.Chmod(w.cfg.Dir, dirMode))
		w.refused(w.later(), keys.StateMissing)
		w.refused(w.restart(), keys.StateMissing, "Problem since at least 2000-01-01 00:02:00 UTC.")
		taken := w.pending("value missing ~2m0s-")
		w.must(os.Chmod(w.cfg.Dir, readOnly))
		if err := w.keeper.Taken(&taken[none]); err == nil {
			t.Error("a period was let go of without the volume")
		}
		w.pending("value missing ~2m0s-")
		w.must(os.Chmod(w.cfg.Dir, dirMode))
	})
}

func TestAPeriodIsOfferedUntilItIsTaken(t *testing.T) {
	inBubble(t, func(w *world) {
		key := w.current(valueName)
		w.remove(valueName)
		w.refused(w.later(), keys.StateMissing)
		started := w.pending("value missing 1m0s-")
		// A crash after the ledger entry and before Taken: the same ID comes again.
		w.refused(w.restart(), keys.StateMissing)
		if again := w.pending("value missing 1m0s-"); again[none].ID != started[none].ID {
			t.Errorf("ID = %q, then %q", started[none].ID, again[none].ID)
		}
		w.take(started)
		w.pending()
		w.refused(w.restart(), keys.StateMissing)
		w.pending()
		w.put(valueName)
		w.set(valueName, key, noText)
		w.must(w.later())
		w.started()
		ended := w.pending("value missing 1m0s-2m0s")
		if ended[none].ID != started[none].ID {
			t.Errorf("ID = %q at the start, %q at the end", started[none].ID, ended[none].ID)
		}
		w.take(ended)
		w.take(ended)
		w.pending()
		w.started()
		w.pending()
	})
}

func TestPeriodsOfOneInstantAreTakenOneByOne(t *testing.T) {
	inBubble(t, func(w *world) {
		key := w.current(valueName)
		for range two {
			w.set(valueName, noText, noText)
			_ = w.keeper.Check(w.t.Context())
			w.set(valueName, key, noText)
			w.must(w.keeper.Check(w.t.Context()))
		}
		found := w.pending("value missing 0s-0s", "value missing 0s-0s")
		w.take(found[:one])
		w.pending("value missing 0s-0s")
		w.take(found)
		// The first one is forgotten by now.
		w.take(found[:one])
		w.pending()
	})
}

func TestAPeriodThatEndsBeforeItsStartIsTaken(t *testing.T) {
	inBubble(t, func(w *world) {
		key := w.current(hashName)
		w.set(hashName, noText, noText)
		w.refused(w.later(), keys.StateMissing)
		started := w.pending("fingerprint missing 1m0s-")
		w.set(hashName, key, noText)
		w.must(w.later())
		w.take(started)
		w.pending("fingerprint missing 1m0s-2m0s")
	})
}

// Only records tell that discovery has another key, so a check alone never ends that, not even after a restart.
func TestAnotherKeyInDiscoveryIsRememberedOverARestart(t *testing.T) {
	for name, tc := range map[string]struct {
		own  bool
		want string
	}{"own Secret": {true, keys.StateDifferent}, "Secret of Telark": {false, keys.StateStale}} {
		t.Run(name, func(t *testing.T) {
			inBubble(t, func(w *world) {
				right, wrong := w.current(hashName), releases.NewKey()
				if tc.own {
					w.cfg.HashSecret = noText
				}
				w.started()
				w.must(w.allowed(right))
				time.Sleep(time.Minute)
				w.refused(w.allowed(wrong), tc.want, "Problem since 2000-01-01 00:01:00 UTC.")
				if err := w.later(); err == nil {
					t.Error("a check ended the problem")
				}
				w.refused(w.restart(), tc.want, "Problem since 2000-01-01 00:01:00 UTC.", w.hashID(wrong))
				w.must(w.allowed(right))
				w.must(w.later())
				w.pending("fingerprint " + tc.want + " 1m0s-2m0s")
				w.started()
				w.must(w.allowed(right))
				w.started()
				w.refused(w.allowed(wrong), tc.want, "Problem since 2000-01-01 00:03:00 UTC.")
			})
		})
	}
}
