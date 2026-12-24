package keys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
)

// Pending are the periods whose start or end the ledger does not have yet. Only what is on the volume is offered.
func (k *Keeper) Pending() []Period {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.unsaved {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(k.periods), func(p Period) bool { return p.Unsure || p.Told && p.End.IsZero() })
}

// Taken lets go of a period from Pending once the ledger has it. After an error or a crash it is offered again.
func (k *Keeper) Taken(p *Period) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	next := slices.Clone(k.periods)
	i := slices.IndexFunc(next, func(q Period) bool { return q.ID == p.ID })
	switch {
	case i < none:
		return nil
	case p.End.IsZero():
		next[i].Told = true
	default:
		next = slices.Delete(next, i, i+one)
	}
	if err := k.write(periodsFile, next); err != nil {
		return err
	}
	k.periods, k.unsaved = next, false
	return nil
}

// follow opens, changes and ends the periods. While the known IDs cannot be read, nothing is said about a single key.
func (k *Keeper) follow(now, valueEnd, hashEnd time.Time) {
	if k.value.State == StateDamaged {
		k.period(&k.value, false, now, now)
		return
	}
	k.period(&Problem{}, false, now, now)
	p, exact := k.value, k.valueSeen
	if p.State == noText {
		p = k.seal
	}
	p.Key = KeyValue
	k.period(&p, exact, now, valueEnd)
	p, exact = k.hash, k.hashSeen
	if p.State == noText {
		p, exact = k.record, k.recordSeen
	}
	p.Key = KeyFingerprint
	k.period(&p, exact, now, hashEnd)
	k.valueSeen = k.valueSeen || k.value.State == noText
	k.hashSeen = k.hashSeen || k.hash.State == noText
}

// period is exact if this process saw the key work before. It ends once the key works again, and not when its problem changes.
func (k *Keeper) period(p *Problem, exact bool, now, end time.Time) {
	i := k.open(p.Key)
	switch {
	case p.State == noText && i < none:
		return
	case p.State == noText:
		k.periods[i].End = later(k.periods[i].Start, end)
	case i < none:
		k.periods = append(k.periods, Period{
			ID: p.Key + idMark + now.Format(time.RFC3339Nano), Key: p.Key, State: p.State, FoundID: p.FoundID, Start: now, Exact: exact,
		})
	case p.State == StateUnread || p.State == k.periods[i].State && p.FoundID == k.periods[i].FoundID:
		return
	default:
		k.periods[i].State, k.periods[i].FoundID = p.State, p.FoundID
	}
	k.unsaved = true
}

func (k *Keeper) open(key string) int {
	return slices.IndexFunc(k.periods, func(p Period) bool { return p.Key == key && p.End.IsZero() && !p.Unsure })
}

// savePeriods is tried again at each check: until it works, a restart knows no start.
func (k *Keeper) savePeriods() {
	if !k.unsaved {
		return
	}
	if err := k.write(periodsFile, k.periods); err != nil {
		if !k.warned {
			lg.Warn(fmt.Sprintf(logUnsaved, err))
		}
		k.warned = true
		return
	}
	k.unsaved, k.warned = false, false
}

// loadPeriods keeps a damaged file under a second name, and goes on without it.
func (k *Keeper) loadPeriods() {
	path := filepath.Join(k.cfg.Dir, periodsFile)
	raw, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var periods []Period
	if err == nil {
		err = json.Unmarshal(raw, &periods)
	}
	if err != nil {
		kept, keepErr := durable.Keep(path)
		lg.Error(fmt.Sprintf(logPeriods, path, errors.Join(err, keepErr), kept))
		return
	}
	k.periods = periods
}

// resume keeps a problem only records can tell of: the Secret alone does not show that discovery has the right key again.
func (k *Keeper) resume() {
	if i := k.open(KeyValue); i >= none {
		switch p := k.periods[i]; p.State {
		case StateStale:
			k.seal = k.sealing().fromRecord(p.FoundID)
		case StateDifferent:
			k.refused = p.FoundID
		}
	}
	i := k.open(KeyFingerprint)
	if i < none || k.known.Hash == noText && k.periods[i].FoundID != noText {
		return
	}
	p := k.periods[i]
	if p.State == StateStale || k.cfg.HashSecret == noText && (p.State == StateDifferent || p.State == StateMissing) {
		k.record = k.fingerprint().fromRecord(p.FoundID)
	}
}

func (k *Keeper) write(name string, content any) error {
	err := durable.MakeDir(filepath.Dir(k.cfg.Dir), k.cfg.Dir)
	if err != nil {
		return err
	}
	return durable.WriteFile(filepath.Join(k.cfg.Dir, name), func(w io.Writer) error { return json.NewEncoder(w).Encode(content) })
}
