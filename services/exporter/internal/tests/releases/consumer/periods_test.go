package consumer_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/tests/contract"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const readOnly = 0o500

// told is the periods in the ledger, checked against how many of them have an end.
func (w *world) told(all, ended int) []*model.Period {
	w.t.Helper()
	var found []*model.Period
	for _, entry := range w.entries() {
		if entry.Period != nil {
			found = append(found, entry.Period)
			if !entry.Period.End.IsZero() {
				ended--
			}
		}
	}
	if len(found) != all || ended != none {
		w.t.Fatalf("periods in the ledger = %+v, want %d", found, all)
	}
	return found
}

// again is the exporter after a restart.
func (w *world) again(now time.Time) *world {
	w.t.Helper()
	next := newWorld(w.t, restored(w.t, read(w.t, w.dir)))
	next.open(now)
	return next
}

func TestAPeriodWithoutValuesIsToldAtItsStartAndItsEnd(t *testing.T) {
	t.Parallel()
	w := start(t)
	before := time.Now()
	w.lose()
	for range two {
		w.cycle(t0)
		w.told(one, none)
		w = w.again(t0)
	}
	w.cycle(t0)
	w.restore()
	w.cycle(t0)
	w.cycle(t0)
	found := w.told(two, one)
	opened, ended := found[none], found[one]
	if opened.ID != ended.ID || !opened.Start.Equal(ended.Start) || opened.Start.Before(before) || !ended.End.After(ended.Start) {
		t.Errorf("start %+v and end %+v do not tell of the same period", opened, ended)
	}
	if left := w.cfg.Keys.Pending(); len(left) != none {
		t.Errorf("still offered: %+v", left)
	}
}

func TestAPeriodTheKeeperCannotLetGoOfIsToldOnce(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.lose()
	dir := filepath.Join(w.dir, keysDir)
	w.must(os.Chmod(dir, readOnly))
	t.Cleanup(func() { w.must(os.Chmod(dir, dirMode)) })
	for range two {
		w.cycle(t0)
		w.told(one, none)
	}
	if n := len(w.cfg.Keys.Pending()); n != one {
		t.Fatalf("offered = %d, want the period again", n)
	}
	w.must(os.Chmod(dir, dirMode))
	w.cycle(t0)
	w.told(one, none)
	if left := w.cfg.Keys.Pending(); len(left) != none {
		t.Errorf("still offered: %+v", left)
	}
}

func TestAFullLedgerTellsSessionsAndPeriodsLater(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.lose()
	_, done := w.offer([]model.Event{session(shell, alice, namespace, t0)})
	w.full(at(time.Minute))
	w.full(at(two * time.Minute))
	if n := len(w.cfg.Keys.Pending()); n != one {
		t.Errorf("offered = %d, want the period until the ledger has it", n)
	}
	w.finish(at(hours*time.Minute), done)
	w.told(one, none)
	if n := w.count(model.EntryAccess); n != one {
		t.Errorf("sessions = %d, want %d", n, one)
	}
}

func TestARecordOfADiscoveryWithoutAKeyIsAPeriod(t *testing.T) {
	t.Parallel()
	w := start(t)
	rec := write(at(time.Minute), "1", "2")
	rec.Write.Changes = []releases.Change{{Path: "data.mode", Op: releases.OpAdd, NoNew: releases.WhyNoKey}}
	w.send(first, rec)
	w.cycle(at(two * time.Minute))
	if found := w.told(one, none)[none]; found.Key != keys.KeyFingerprint || !found.Start.Equal(rec.At) {
		t.Errorf("period = %+v, want the fingerprint key from the record on", found)
	}
}

func TestAValueOfAnUnknownKeyIsKeptAndToldOnce(t *testing.T) {
	t.Parallel()
	w := start(t)
	other := releases.NewKey()
	rec := valued(write(time.Now().UTC(), "1", "2"))
	rec.Values[none].KeyID = keyID(other)
	w.send(first, rec)
	w.cycle(t0)
	w.told(none, none)
	if _, stored, err := w.values.Get(secretHash); err != nil || !stored {
		t.Errorf("the value of the unknown key is stored = %v, %v", stored, err)
	}
	w = w.again(t0)
	w.mount(other)
	if w.cfg.Keys.Check(t.Context()) == nil {
		t.Fatal("the other key was not noticed")
	}
	for range two {
		w.cycle(t0)
		if found := w.told(one, none)[none]; !found.Start.Equal(rec.At) || !found.Exact {
			t.Errorf("period = %+v, want it from the first value on", found)
		}
	}
	w = w.again(t0)
	w.restore()
	for range two {
		w.cycle(t0)
		w.told(two, one)
	}
}

func TestAPeriodNeedsTheLedgerToBeRead(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.send(first, scope())
	w.cycle(t0)
	path := filepath.Join(w.dir, segment)
	w.must(errors.Join(os.Remove(path), os.Mkdir(path, dirMode)))
	w.lose()
	if err := w.consumer.Cycle(t.Context(), t0); !errors.Is(err, syscall.EISDIR) {
		t.Errorf(wantErr, err, syscall.EISDIR)
	}
	if n := len(w.cfg.Keys.Pending()); n != one {
		t.Errorf("offered = %d, want the period still", n)
	}
}

func TestNothingOfACommandOrAKeyIsStored(t *testing.T) {
	t.Parallel()
	w := start(t)
	w.lose()
	const event = `{"kind":"EventList","apiVersion":"audit.k8s.io/v1","items":[{"level":"RequestResponse","auditID":"exec-1",` +
		`"stage":"ResponseComplete","requestURI":"/api/v1/namespaces/shop/pods/web/exec?command=%[1]s&container=app","verb":"get",` +
		`"user":{"username":"alice"},"userAgent":"%[1]s","objectRef":{"resource":"pods","subresource":"exec","namespace":"shop",` +
		`"name":"web"},"responseStatus":{"code":101},"requestObject":{"command":["%[1]s"]},"responseObject":{"env":"%[1]s"},` +
		`"requestReceivedTimestamp":"2026-03-02T09:00:00Z","stageTimestamp":"2026-03-02T09:30:00Z","annotations":{"note":"%[1]s"}}]}`
	command := url.QueryEscape(contract.Markers()[none])
	raw := fmt.Sprintf(event, command)
	events, _, err := audit.Decode(strings.NewReader(raw), model.InputWebhook, "")
	w.must(err)
	w.take(t0, events...)
	w.told(one, none)
	found := false
	for name, content := range read(t, w.dir) {
		contract.NoMarker(t, name, string(content))
		found = found || bytes.Contains(content, []byte(`"us":"alice"`))
		if bytes.Contains(content, []byte(command)) || bytes.Contains(content, []byte(mountedKey)) {
			t.Errorf("%s holds the command or the key", name)
		}
	}
	if !found || w.count(model.EntryAccess) != one {
		t.Error("the session is not in the ledger")
	}
}
