package keys_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
)

const (
	again    = "discovery-b/2000-01-01T01:00:00Z"
	newPod   = "discovery-c/2000-01-01T01:00:00Z"
	silence  = 3 * time.Minute
	progress = 30 * time.Second
)

// shows wants a problem with this key alone, or none at all.
func (r *replicas) shows(want bool, why string) {
	r.t.Helper()
	found := r.keeper.Status()
	if (len(found) != none) != want || want && (len(found) != one || found[none].Key != r.key) {
		r.t.Errorf("problems = %+v, want one: %v, because %s", found, want, why)
	}
}

// goesOn is another replica that reports for some time.
func (r *replicas) goesOn(producer string, d time.Duration) {
	r.t.Helper()
	for range d / progress {
		time.Sleep(progress)
		r.producer = producer
		r.hears(releases.KindProgress, noText)
	}
}

// A record from the time without the Secret is still to come when the exporter finds the Secret again.
func TestAProblemIsNotOverWithTheSecret(t *testing.T) {
	inBubble(t, func(w *world) {
		hash, right := w.current(hashName), w.current(valueName)
		w.remove(hashName)
		w.refused(w.later(), keys.StateMissing)
		time.Sleep(time.Second)
		made := time.Now()
		time.Sleep(time.Second)
		w.put(hashName)
		w.set(hashName, hash, noText)
		w.again()
		w.producer = second
		err := w.record(noText, noText, made)
		if err == nil || strings.Contains(err.Error(), "Problem since") || !strings.Contains(err.Error(), fromRecord(made)) {
			t.Errorf("error = %v, want one with the time of the record alone", err)
		}
		if found := w.keeper.Status(); len(found) != one || !found[none].Since.IsZero() {
			t.Errorf("problems = %+v, want one without a start", found)
		}
		w.must(w.record(w.hashID(hash), w.valueID(right), time.Now()))
		w.must(w.later())
	})
}

func TestTheValueKeyIsMissedWhileTheOtherSecretIsBroken(t *testing.T) {
	inBubble(t, func(w *world) {
		hash := w.current(hashName)
		w.remove(hashName)
		w.refused(w.later(), keys.StateMissing)
		_ = w.record(w.hashID(hash), noText, time.Now())
		w.put(hashName)
		w.set(hashName, hash, noText)
		if err := w.later(); err == nil || !strings.HasPrefix(err.Error(), lastWithout+"value key") {
			t.Errorf("error = %v, want one about the value key", err)
		}
		w.must(w.allowed(hash))
	})
}

// The rotation clears the newest record, and the one before it was made with a key nobody has.
func TestARotationEndsAnEarlierProblem(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		w.must(w.record(hash, w.valueID(releases.NewKey()), time.Now()))
		time.Sleep(time.Second)
		w.must(w.record(hash, w.valueID(other), time.Now()))
		w.mount(other, right)
		time.Sleep(grace)
		w.must(w.later())
		if found := w.keeper.Pending(); len(found) != one || found[none].End.IsZero() {
			t.Errorf("periods = %+v, want one that ended", found)
		}
	})
}

func TestAnUnknownKeyAfterNoneIsStillAProblem(t *testing.T) {
	owned(t, func(w *world, hash, _, other string) {
		_ = w.record(hash, noText, time.Now())
		time.Sleep(time.Second)
		_ = w.record(hash, w.valueID(other), time.Now())
		if w.keeper.Check(w.t.Context()) == nil {
			t.Error("the problem is over without the right key")
		}
	})
}

// Nothing is written after the key is back, but a new discovery opens its streams.
func TestAnOpenStreamShowsTheRightFingerprintKey(t *testing.T) {
	inBubble(t, func(w *world) {
		hash := w.hashID(w.current(hashName))
		w.producer = second
		_ = w.record(noText, noText, time.Now())
		w.producer = again
		w.hears(releases.KindOpen, noText)
		if w.later() == nil {
			t.Error("the problem is over, and discovery came back without its key")
		}
		w.hears(releases.KindOpen, hash)
		w.must(w.later())
		w.pending("fingerprint stale 0s-1m0s")
	})
}

func TestAnOpenStreamStartsNoProblem(t *testing.T) {
	inBubble(t, func(w *world) {
		w.producer = second
		w.hears(releases.KindOpen, noText)
		w.hears(releases.KindOpen, "any")
		w.must(w.later())
		w.pending()
	})
}

// A lone replica that is silent stays: the time of the records stands still.
func TestASilentReplicaCountsUntilTheOthersTold(t *testing.T) {
	eachKey(t, func(r *replicas) {
		r.wrong(time.Now())
		time.Sleep(time.Hour)
		_ = r.later()
		r.shows(true, "no other replica is there")
		r.goesOn(newPod, 2*silence)
		r.again()
		r.shows(true, "the new one did not tell of its key")
		r.producer = newPod
		_ = r.allow(r.hash, r.value, time.Now())
		r.shows(true, "the exporter just started")
		r.goesOn(newPod, silence)
		r.shows(true, "it is silent for three minutes only")
		r.goesOn(newPod, progress)
		r.shows(false, "it is gone")
		r.must(r.later())
	})
}

func TestAReplicaThatStartsAgainReplacesItself(t *testing.T) {
	eachKey(t, func(r *replicas) {
		r.wrong(time.Now())
		r.producer = again
		_ = r.allow(r.hash, r.value, time.Now())
		r.shows(false, "it has the right keys now")
		// A record of its last start comes again after a crash.
		r.wrong(at(-60))
		r.shows(false, "that start is over")
	})
}

func TestFewProducersAreRemembered(t *testing.T) {
	inBubble(t, func(w *world) {
		const many = 40
		for n := range many {
			w.producer = "discovery-" + strconv.Itoa(n) + "/1"
			_ = w.record(noText, noText, time.Now())
			time.Sleep(2 * silence)
		}
		if n := strings.Count(w.volume(), `"discovery-`); n > 17 {
			t.Errorf("producers = %d, want few", n)
		}
		if w.keeper.Check(w.t.Context()) == nil {
			t.Error("the problem is over without the right key")
		}
	})
}
