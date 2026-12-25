package keys_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	typed "k8s.io/client-go/kubernetes/typed/core/v1"
)

const (
	seeds  = 8
	ten    = 10
	first  = "discovery-a/2000-01-01T00:00:00Z"
	second = "discovery-b/2000-01-01T00:00:00Z"
)

// replicas are two of discovery: one with the right keys, the other with one wrong key.
type replicas struct {
	*world
	key          string
	hash, value  string
	right, wrong func(at time.Time)
	// fixed is a record of the replica that was wrong, with the right keys.
	fixed func(made time.Time) error
}

func eachKey(t *testing.T, test func(r *replicas)) {
	for _, key := range []string{keys.KeyValue, keys.KeyFingerprint} {
		t.Run(key, func(t *testing.T) {
			owned(t, func(w *world, hash, right, other string) {
				wrongHash, wrongValue := hash, w.valueID(other)
				if key == keys.KeyFingerprint {
					wrongHash, wrongValue = w.hashID(other), w.valueID(right)
				}
				test(&replicas{
					world: w, key: key, hash: hash, value: w.valueID(right),
					right: func(made time.Time) { w.producer = first; _ = w.allow(hash, w.valueID(right), made) },
					wrong: func(made time.Time) { w.producer = second; _ = w.allow(wrongHash, wrongValue, made) },
					fixed: func(made time.Time) error { w.producer = second; return w.record(hash, w.valueID(right), made) },
				})
			})
		})
	}
}

// ends wants one period of this key, from the first minute until this long after it, and no problem left.
func (r *replicas) ends(after time.Duration) {
	r.t.Helper()
	time.Sleep(grace)
	r.must(r.fixed(time.Now()))
	_ = r.later()
	r.pending(fmt.Sprintf("%s stale 1m0s-%s", r.key, time.Minute+after))
	if left := r.keeper.Status(); len(left) != none {
		r.t.Errorf("problems = %+v, want none", left)
	}
}

func at(n int) time.Time { return began.Add(time.Minute + time.Duration(n)*time.Second) }

// dice are the same in each run.
type dice struct{ *rand.PCG }

func (d dice) upTo(n uint64) uint64 { return d.Uint64() % n }

// Whatever the order, the checks and the crashes: a record that was not in the ledger yet comes again after a crash.
func TestRecordsInAnyOrderAreOnePeriod(t *testing.T) {
	for seed := range uint64(seeds) {
		t.Run(strconv.FormatUint(seed, ten), func(t *testing.T) {
			eachKey(t, func(r *replicas) {
				dice := dice{rand.NewPCG(seed, seed)}
				time.Sleep(time.Minute)
				records := []func(){
					func() { r.wrong(at(0)) }, func() { r.wrong(at(10)) }, func() { r.wrong(at(20)) }, func() { r.right(at(30)) },
				}
				for len(records) > none {
					i := slices.IndexFunc(records, func(func()) bool { return dice.upTo(two) == none })
					i = max(i, none)
					record := records[i]
					records = slices.Delete(records, i, i+one)
					record()
					if dice.upTo(two) == none {
						_ = r.later()
					}
					switch dice.upTo(tries) {
					case none:
						r.again()
						record()
					case one:
						_ = r.keeper.Pending()
						_ = r.later()
						r.again()
						record()
					case two:
						_ = r.keeper.Pending()
						_ = r.later()
						r.again()
					default:
					}
					_ = r.keeper.Pending()
				}
				r.ends(30 * time.Second)
			})
		})
	}
}

func TestALateRecordOfAPeriodInTheLedgerChangesNothing(t *testing.T) {
	eachKey(t, func(r *replicas) {
		time.Sleep(time.Minute)
		r.wrong(at(10))
		r.right(at(30))
		time.Sleep(grace)
		r.must(r.fixed(time.Now()))
		_ = r.later()
		r.take(r.keeper.Pending())
		for range two {
			r.wrong(at(20))
			_ = r.later()
			r.pending()
			r.again()
		}
		// This one is older than the period, whose end the ledger has.
		r.wrong(at(0))
		r.ends(10 * time.Second)
	})
}

func TestAReplicaWithAWrongKeyKeepsThePeriodOpen(t *testing.T) {
	eachKey(t, func(r *replicas) {
		const checks = 12
		for i := range checks {
			for n := range two {
				r.wrong(at(30*i + n))
				r.right(at(30*i + n))
			}
			time.Sleep(30 * time.Second)
			_ = r.keeper.Check(r.t.Context())
		}
		if found := r.keeper.Pending(); len(found) != one || !found[none].End.IsZero() {
			r.t.Errorf("periods = %+v, want one that goes on", found)
		}
		last := 30 * time.Second * (checks - one)
		r.ends(last + time.Second)
	})
}

// The replica with the right key was faster. The other one still has the wrong key until it tells of another.
func TestALateRecordIsNoProblemThatStays(t *testing.T) {
	eachKey(t, func(r *replicas) {
		time.Sleep(time.Minute)
		r.right(at(30))
		_ = r.keeper.Pending()
		r.again()
		r.wrong(at(0))
		time.Sleep(grace)
		if r.later() == nil {
			r.t.Error("the problem is over, and the replica with the wrong key did not say so")
		}
		r.ends(30 * time.Second)
	})
}

// The clock of a replica can be ahead: its record is no proof for what comes after.
func TestARightRecordFromTheFutureEndsNothing(t *testing.T) {
	eachKey(t, func(r *replicas) {
		r.right(time.Now().Add(time.Hour))
		time.Sleep(time.Second)
		r.wrong(time.Now())
		time.Sleep(grace)
		if r.later() == nil {
			r.t.Error("the period ended without a right record")
		}
	})
}

func TestTheSecretAndDiscoveryAreWrongOverARestart(t *testing.T) {
	inBubble(t, func(w *world) {
		right, other := w.current(hashName), releases.NewKey()
		time.Sleep(time.Minute)
		w.set(hashName, other, noText)
		w.refused(w.allowed(other), keys.StateStale)
		w.refused(w.later(), keys.StateDifferent)
		w.refused(w.restart(), keys.StateDifferent)
		w.set(hashName, right, noText)
		w.says(lastWith + "fingerprint key (ID " + w.hashID(other) + ") than the " + hashName + " Secret has (ID " +
			w.hashID(right) + "). Problem since 2000-01-01 00:01:00 UTC." + fromRecord(time.Now()) + until)
		w.must(w.allowed(right))
		w.must(w.later())
		w.pending("fingerprint different 1m0s-2m0s")
	})
}

func TestAProblemEndsWhileTheOtherKeyIsMissing(t *testing.T) {
	inBubble(t, func(w *world) {
		right, value := w.current(hashName), w.current(valueName)
		w.cfg.HashSecret = noText
		w.started()
		w.must(w.allowed(right))
		time.Sleep(time.Minute)
		if w.record(noText, noText, time.Now()) == nil {
			t.Error("discovery without a key is no problem")
		}
		w.remove(valueName)
		if w.later() == nil || w.allowed(right) == nil {
			t.Error("values are stored without a value key")
		}
		w.put(valueName)
		w.set(valueName, value, noText)
		w.must(w.later())
		w.pending("fingerprint missing 1m0s-2m0s", "value missing 2m0s-3m0s")
	})
}

func TestARestartWithoutTheSecretBlamesNoRightRecord(t *testing.T) {
	inBubble(t, func(w *world) {
		right := w.current(valueName)
		w.remove(valueName)
		w.refused(w.restart(), keys.StateMissing)
		w.refused(w.allowed(w.current(hashName)), keys.StateMissing)
		w.put(valueName)
		w.set(valueName, right, noText)
		w.must(w.later())
	})
}

// The record was not in the ledger before the crash, so it comes again, and now its value is not stored.
func TestTheRecordThatEndedAPeriodCanLoseItsValue(t *testing.T) {
	eachKey(t, func(r *replicas) {
		time.Sleep(time.Minute)
		r.wrong(at(0))
		_ = r.fixed(at(10))
		time.Sleep(grace)
		_ = r.later()
		r.take(r.keeper.Pending())
		time.Sleep(time.Minute)
		r.mount(noText, noText)
		r.again()
		_ = r.fixed(at(10))
		r.pending("value missing ~1m10s-")
	})
}

// The exporter stopped after the ledger had the period and before it let go of it, so nothing can be added to that one.
func TestALateRecordBeforeAPeriodInTheLedgerIsNotLost(t *testing.T) {
	eachKey(t, func(r *replicas) {
		time.Sleep(time.Minute)
		r.wrong(at(10))
		time.Sleep(grace)
		_ = r.fixed(at(20))
		_ = r.later()
		held := r.pending(r.key + " stale 1m10s-1m20s")
		r.again()
		r.wrong(at(0))
		r.take(held)
		r.must(r.fixed(time.Now()))
		_ = r.later()
		r.pending(r.key + " stale 1m0s-1m10s")
	})
}

func TestAnUnknownKeyIsPartOfTheProblemThatFollows(t *testing.T) {
	owned(t, func(w *world, hash, _, other string) {
		_ = w.record(hash, w.valueID(other), time.Now())
		w.mount(noText, noText)
		_ = w.later()
		w.mount(other, noText)
		_ = w.later()
		w.pending("value different 1m0s-")
	})
}

func TestARotationClearsOnlyItsOwnKey(t *testing.T) {
	owned(t, func(w *world, hash, right, other string) {
		w.must(w.record(hash, w.valueID(other), time.Now()))
		time.Sleep(time.Second)
		strange := w.valueID(releases.NewKey())
		w.must(w.record(hash, strange, time.Now()))
		w.must(w.record(hash, w.valueID(releases.NewKey()), ago(time.Second/two)))
		w.mount(other, right)
		w.must(w.later())
		time.Sleep(grace)
		if w.later() == nil {
			t.Error("the other key is no problem")
		}
		if found := w.pending("value stale 1m0.5s-"); found[none].FoundID != strange {
			t.Errorf("key = %s, want %s", found[none].FoundID, strange)
		}
	})
}

func TestManyUnknownKeysAreOnePeriodAndFewChecks(t *testing.T) {
	inBubble(t, func(w *world) {
		const many = 50
		hash, right := w.hashID(w.current(hashName)), w.current(valueName)
		w.client.ClearActions()
		for range many {
			w.must(w.record(hash, w.valueID(releases.NewKey()), time.Now()))
		}
		if n := len(w.client.Actions()); n != two {
			t.Errorf("reads = %d, want one check of both Secrets", n)
		}
		// All it remembers of them is few, and a rotation among them clears none of the others.
		other := releases.NewKey()
		w.set(valueName, other, right)
		w.must(w.later())
		time.Sleep(grace)
		w.must(w.record(hash, w.valueID(other), time.Now()))
		w.must(w.later())
		w.must(w.later())
		if found := w.pending("value stale 0s-6m0s"); len(found[none].Unknown) > 9 {
			t.Errorf("remembered keys = %d", len(found[none].Unknown))
		}
	})
}

// slow is an API server that does not answer.
type slow struct {
	typed.SecretInterface
	on bool
}

func (s *slow) Get(ctx context.Context, name string, opts metav1.GetOptions) (*corev1.Secret, error) {
	if s.on {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return s.SecretInterface.Get(ctx, name, opts)
}

func TestAnAPIServerThatHangsHardlyHoldsUpTheRecords(t *testing.T) {
	inBubble(t, func(w *world) {
		api := &slow{SecretInterface: w.cfg.Secrets}
		w.cfg.Secrets = api
		w.started()
		time.Sleep(time.Minute)
		api.on = true
		hash := w.hashID(w.current(hashName))
		// The check of the ticker hangs too, and a record does not wait for it either.
		checked := make(chan struct{})
		go func() {
			defer close(checked)
			_ = w.keeper.Check(w.t.Context())
		}()
		time.Sleep(time.Millisecond)
		from := time.Now()
		for range tries {
			w.must(w.record(hash, w.valueID(releases.NewKey()), time.Now()))
		}
		if took := time.Since(from); took > two*time.Second {
			t.Errorf("the records waited %s", took)
		}
		<-checked
	})
}
