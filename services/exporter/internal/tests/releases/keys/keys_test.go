package keys_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
)

func TestEmptySecretsAreFilledOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.started()
	value, hash := w.current(valueName), w.current(hashName)
	if value == hash || w.saved() != (saved{Value: w.valueID(value), Hash: w.hashID(hash)}) {
		t.Fatalf("the saved IDs %v do not name the two keys", w.saved())
	}
	w.must(w.allowed(hash))
	w.started()
	w.must(w.allowed(hash))
	w.updated(two)
	if w.current(valueName) != value || w.current(hashName) != hash {
		t.Error("a restart changed a key")
	}
	if err := w.record(noText, noText, time.Now()); err == nil {
		t.Errorf(wantErr, err, releases.ErrNoKey)
	}
}

func TestAKnownKeyThatIsNotThereStopsTheValues(t *testing.T) {
	t.Parallel()
	other := releases.NewKey()
	for _, name := range []string{valueName, hashName} {
		for what, tc := range map[string]struct {
			change func(w *world)
			want   string
			text   string
		}{
			"deleted":      {func(w *world) { w.remove(name) }, keys.StateMissing, restore},
			"made again":   {func(w *world) { w.remove(name); w.put(name) }, keys.StateMissing, restore},
			"emptied":      {func(w *world) { w.set(name, " \n", noText) }, keys.StateMissing, restore},
			"replaced":     {func(w *world) { w.set(name, other, noText) }, keys.StateDifferent, restore},
			"no key":       {func(w *world) { w.set(name, garbage, noText) }, keys.StateUnusable, restore},
			"only the old": {func(w *world) { w.set(name, noText, other) }, keys.StateMissing, restore},
		} {
			t.Run(name+" "+what, func(t *testing.T) {
				t.Parallel()
				w := newWorld(t)
				w.started()
				key, ids := w.current(name), w.saved()
				tc.change(w)
				w.refused(w.keeper.Check(t.Context()), tc.want)
				// Both services start again: that heals nothing and makes no key.
				w.refused(w.restart(), tc.want, name, tc.text)
				w.updated(two)
				if w.saved() != ids {
					t.Errorf("the saved IDs went from %v to %v", ids, w.saved())
				}
				if what == "deleted" {
					w.put(name)
				}
				w.set(name, key, noText)
				w.must(w.keeper.Check(t.Context()))
				w.must(w.allowed(w.current(hashName)))
			})
		}
	}
}

func TestAValueKeyIsRotated(t *testing.T) {
	t.Parallel()
	for _, own := range []bool{false, true} {
		w := newWorld(t)
		set := func(current, previous string) { w.set(valueName, current, previous) }
		first, second, third := releases.NewKey(), releases.NewKey(), releases.NewKey()
		if own {
			w.cfg.ValueSecret, set = noText, w.mount
		}
		set(first, noText)
		w.started()
		set(second, first)
		w.must(w.keeper.Check(t.Context()))
		if got := w.saved().Value; got != w.valueID(second) {
			t.Errorf("own %t: saved ID = %s, want the new key's", own, got)
		}
		w.must(w.allowed(w.current(hashName)))
		set(second, noText)
		w.started()
		set(third, first)
		w.refused(w.restart(), keys.StateDifferent, "previous")
	}
}

// A record names the key its discovery started with, which can be another one than the Secret has now.
func TestARecordWithAnotherHashingKeyLosesItsValues(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.started()
	stale := releases.NewKey()
	for range two {
		w.refused(w.allowed(stale), keys.StateStale, "Discovery uses another fingerprint key (ID "+w.hashID(stale)+") than the "+
			hashName+" Secret has (ID "+w.saved().Hash+"). "+reload)
	}
	w.must(w.allowed(w.current(hashName)))
	w.must(w.keeper.Check(t.Context()))
}

func TestTheUsersOwnSecretsAreNeverWritten(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.cfg.ValueSecret, w.cfg.HashSecret = noText, noText
	w.refused(w.restart(), keys.StateMissing, ownValue)
	w.mount(releases.NewKey(), noText)
	w.started()
	if err := w.record(noText, noText, time.Now()); err == nil {
		t.Errorf(wantErr, err, releases.ErrNoKey)
	}
	if got := w.saved().Hash; got != noText {
		t.Errorf("saved hashing key ID = %q before any record with one", got)
	}
	w.updated(none)
}

func TestTheSigningKeyIsNoReleaseKey(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.cfg.SigningKey = releases.NewKey()
	w.set(hashName, w.cfg.SigningKey, noText)
	w.refused(w.restart(), keys.StateUnusable, hashName)
}

func TestTheUsersOwnHashingKeyIsKnownFromTheRecords(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.cfg.ValueSecret, w.cfg.HashSecret = noText, noText
	value, hash := releases.NewKey(), releases.NewKey()
	w.mount(value, noText)
	w.started()
	w.must(w.allowed(hash))
	w.started()
	w.must(w.allowed(hash))
	w.refused(w.allowed(releases.NewKey()), keys.StateDifferent, "features.releases.keys.fingerprint.existingSecret")
	w.must(w.allowed(hash))
	w.must(w.keeper.Check(t.Context()))
	w.mount(noText, noText)
	w.refused(w.restart(), keys.StateMissing, ownValue, noBackup)
	w.mount(value, noText)
	w.must(w.keeper.Check(t.Context()))
	w.must(w.allowed(hash))
	w.updated(none)
	if len(w.client.Actions()) != none {
		t.Errorf("the Secrets were asked for: %v", w.client.Actions())
	}
}

func TestAnotherWriterWins(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	theirs := releases.NewKey()
	w.before = func() {
		w.before = func() {}
		w.set(valueName, theirs, noText)
	}
	w.started()
	if w.current(valueName) != theirs || w.saved().Value != w.valueID(theirs) {
		t.Error("the key of the other writer was not taken")
	}
	w.updated(two)
}

func TestEndlessConflictsEndTheTry(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.set(hashName, releases.NewKey(), noText)
	w.before = func() { w.store(w.secret(valueName).DeepCopy()) }
	w.keeper = keys.Open(t.Context(), w.cfg)
	w.updated(tries)
	w.before = func() {}
	w.must(w.keeper.Check(t.Context()))
}

func TestACrashBetweenTheSecretAndTheID(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.started()
	value, hash := w.current(valueName), w.current(hashName)
	// The volume is as it was right before the IDs were saved: nothing there, then the empty proof, then one ID.
	for _, before := range []string{noText, "{}\n", `{"value":"` + w.valueID(value) + `"}`} {
		path := filepath.Join(w.cfg.Dir, idsFile)
		w.must(os.Remove(path))
		if before != noText {
			w.must(os.WriteFile(path, []byte(before), fileMode))
		}
		w.started()
		w.must(w.allowed(hash))
		if w.saved() != (saved{Value: w.valueID(value), Hash: w.hashID(hash)}) {
			t.Errorf("after %q: saved IDs = %v", before, w.saved())
		}
	}
	w.updated(two)
}

func TestNoKeyIsMadeWhenItsIDCannotBeSaved(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.must(os.WriteFile(w.cfg.Dir, nil, fileMode))
	w.refused(w.restart(), keys.StateDamaged, w.cfg.Dir)
	w.must(os.Remove(w.cfg.Dir))
	w.must(os.Mkdir(w.cfg.Dir, readOnly))
	w.refused(w.restart(), keys.StateUnsaved, notSaved)
	w.updated(none)
	// A key that is there already is not used either, until its ID is on the volume.
	hash := releases.NewKey()
	w.set(valueName, releases.NewKey(), noText)
	w.set(hashName, hash, noText)
	w.refused(w.restart(), keys.StateUnsaved, notSaved)
	w.must(os.Chmod(w.cfg.Dir, dirMode))
	w.must(w.keeper.Check(t.Context()))
	w.must(w.allowed(hash))
	w.updated(none)
}

func TestTheUsersHashingKeyIsUsedOnceItsIDIsSaved(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.cfg.HashSecret = noText
	w.started()
	hash := releases.NewKey()
	w.must(os.Chmod(w.cfg.Dir, readOnly))
	w.refused(w.allowed(hash), keys.StateUnsaved, notSaved)
	w.must(os.Chmod(w.cfg.Dir, dirMode))
	w.must(w.allowed(hash))
}

func TestDamagedIDsMakeNoKey(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.must(os.MkdirAll(w.cfg.Dir, dirMode))
	path := filepath.Join(w.cfg.Dir, idsFile)
	w.must(os.WriteFile(path, []byte(garbage), fileMode))
	w.refused(w.restart(), keys.StateDamaged, path)
	w.updated(none)
	w.must(os.Remove(path))
	w.must(w.keeper.Check(t.Context()))
}

func TestAnAPIServerThatIsDown(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.down = true
	w.refused(w.restart(), keys.StateUnread, valueName, hashName, "Telark tries again by itself.")
	w.down = false
	w.must(w.keeper.Check(t.Context()))
	w.down = true
	w.must(w.keeper.Check(t.Context()))
	w.must(w.allowed(w.current(hashName)))
}

func TestAMountedKeyThatCannotBeRead(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.cfg.ValueSecret = noText
	w.must(os.Mkdir(filepath.Join(w.cfg.ValueKeyDir, releases.KeyFileCurrent), dirMode))
	w.refused(w.restart(), keys.StateUnread, ownValue)
}

func TestRunChecksAgain(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		w.started()
		ctx, cancel := context.WithCancel(t.Context())
		go w.keeper.Run(ctx)
		w.remove(hashName)
		time.Sleep(time.Minute)
		synctest.Wait()
		w.refused(w.record("any", w.knownValue(), time.Now()), keys.StateMissing, hashName)
		cancel()
		synctest.Wait()
	})
}

func TestTheTextsNameTheSecretAndTheBackup(t *testing.T) {
	const (
		until = " Until then Telark keeps recording changes, without their values."
		since = " Problem since 2000-01-01 00:01:00 UTC. "
	)
	inBubble(t, func(w *world) {
		ids, other, otherHash := w.saved(), releases.NewKey(), releases.NewKey()
		w.set(valueName, other, noText)
		w.set(hashName, otherHash, noText)
		time.Sleep(time.Minute)
		w.says("The value key is not the one in use until now: the " + valueName + " Secret has the key with the ID " +
			w.valueID(other) + " instead of " + ids.Value + ". " + restore + " If you are rotating the key, put the old one in \"previous\"." +
			since +
			"The fingerprint key is not the one in use until now: the " + hashName + " Secret has the key with the ID " +
			w.hashID(otherHash) + " instead of " + ids.Hash + ". " + restore + since + noBackup + until)
		w.remove(valueName)
		w.set(hashName, noText, noText)
		w.says("The value key is missing: the " + valueName + " Secret no longer has the key with the ID " + ids.Value + ". " + restore + since +
			"The fingerprint key is missing: the " + hashName + " Secret no longer has the key with the ID " + ids.Hash + ". " + restore + since +
			noBackup + until)
		path := filepath.Join(w.cfg.Dir, idsFile)
		w.must(os.WriteFile(path, nil, fileMode))
		w.keeper = keys.Open(w.t.Context(), w.cfg)
		w.says("The file " + path + " on the exporter volume, which names the release keys in use, is damaged or cannot be read: " +
			"unexpected end of JSON input. Stop the exporter, restore its volume from the backup, then start it again. " +
			"No other service has to restart. Problem since at least 2000-01-01 00:01:00 UTC." + until)
	})
}

func TestTheLinkIsOfTheRunningVersion(t *testing.T) {
	t.Parallel()
	const link = "https://github.com/telark/telark/blob/"
	for running, want := range map[string]string{
		version: link + "v0.4.0/" + lostPage, "0.4.0-dev": lostPage, noText: lostPage, "0.4": lostPage, "main": lostPage,
	} {
		w := newWorld(t)
		w.cfg.Version = running
		w.started()
		w.remove(valueName)
		w.refused(w.keeper.Check(t.Context()), keys.StateMissing, " No backup? See "+want+". Until then")
	}
}

func TestTheLinkedPageExists(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.cfg.Version = noText
	w.started()
	w.remove(valueName)
	_, after, _ := strings.Cut(w.keeper.Check(t.Context()).Error(), "No backup? See ")
	page, _, _ := strings.Cut(after, ". ")
	if info, err := os.Stat(filepath.Join(repository, page)); err != nil || !info.Mode().IsRegular() {
		t.Errorf("the message names the page %q: %v", page, err)
	}
}

func TestTheStatusOfAKey(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		w.started()
		if got := w.keeper.Status(); len(got) != none {
			t.Fatalf("status = %+v, want none", got)
		}
		known, other, began := w.saved().Value, releases.NewKey(), time.Now()
		w.set(valueName, other, noText)
		// Neither a later check nor an API server that is down changes what is known.
		for _, down := range []bool{false, false, true} {
			w.down = down
			w.refused(w.keeper.Check(t.Context()), keys.StateDifferent)
			got := w.keeper.Status()
			if len(got) != one || got[none].Key != keys.KeyValue || got[none].Secret != valueName || got[none].KnownID != known ||
				got[none].FoundID != w.valueID(other) || !got[none].Since.Equal(began) {
				t.Errorf("status = %+v", got)
			}
			time.Sleep(time.Minute)
		}
	})
}

func TestAFingerprintKeyNeverReadStopsTheValues(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	w.denied = hashName
	w.must(os.MkdirAll(w.cfg.Dir, dirMode))
	path := filepath.Join(w.cfg.Dir, idsFile)
	w.must(os.WriteFile(path, []byte(garbage), fileMode))
	w.refused(w.restart(), keys.StateDamaged, path)
	w.must(os.Remove(path))
	w.refused(w.keeper.Check(t.Context()), keys.StateUnread, "The fingerprint key could not be checked", hashName)
	w.refused(w.restart(), keys.StateUnread, hashName)
	w.denied = noText
	w.must(w.keeper.Check(t.Context()))
	w.must(w.allowed(w.current(hashName)))
}
