package keys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
)

// Pending are the periods whose start or end the ledger does not have yet. It first saves what the last records told, so that
// a restart knows it once they are in the ledger. Only what is on the volume is offered.
func (k *Keeper) Pending() []Period {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.savePeriods()
	if k.unsaved {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(k.periods), func(p Period) bool { return p.Unsure || p.Done || p.Told && p.End.IsZero() })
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
		next[i].Done = true
		next = slices.DeleteFunc(next, func(q Period) bool { return q.Done && q.Key == p.Key && q.ID != p.ID })
	}
	if err := k.write(periodsFile, file{Periods: next, Rights: k.rights, Facts: k.facts}); err != nil {
		return err
	}
	k.periods, k.unsaved = next, false
	return nil
}

// follow opens, changes and ends the periods. While the known IDs cannot be read, nothing is said about a single key.
// A period can be a little too long or overlap another one, but it is never missing or shorter than the time without values.
func (k *Keeper) follow(now time.Time) {
	if k.value.State == StateDamaged {
		k.broken(noText, &k.value, false, now)
		return
	}
	k.broken(noText, &Problem{}, false, now)
	k.broken(KeyValue, &k.value, k.valueSeen, now)
	k.broken(KeyFingerprint, &k.hash, k.hashSeen, now)
	k.valueSeen = k.valueSeen || k.value.State == noText
	k.hashSeen = k.hashSeen || k.hash.State == noText
	for i := range k.periods {
		p := &k.periods[i]
		if !p.End.IsZero() || p.Unsure || p.Broken || k.wrongs(p.Key) {
			continue
		}
		p.End, k.unsaved = later(p.Start, later(p.Right, p.Back)), true
		if !p.Wrong.IsZero() && p.Right.IsZero() {
			p.End = now
		}
	}
}

// broken notes what a check found. A period is exact if this process saw the key work before, and goes on when its problem changes.
func (k *Keeper) broken(key string, p *Problem, exact bool, now time.Time) {
	i := k.open(key)
	switch {
	case p.State == noText:
		if i >= none && k.periods[i].Broken {
			k.periods[i].Broken, k.periods[i].Back, k.unsaved = false, now, true
		}
		return
	case i < none:
		k.periods = append(k.periods, Period{ID: k.newID(key, now), Key: key, State: p.State, FoundID: p.FoundID, Start: now, Exact: exact})
		i = len(k.periods) - one
	case p.State == StateUnread || p.State == k.periods[i].State && p.FoundID == k.periods[i].FoundID:
		if k.periods[i].Broken {
			return
		}
	default:
		k.periods[i].State, k.periods[i].FoundID = p.State, p.FoundID
	}
	k.periods[i].Broken, k.periods[i].Back, k.unsaved = true, time.Time{}, true
}

func (k *Keeper) newID(key string, now time.Time) string {
	id := key + idMark + now.Format(time.RFC3339Nano)
	if slices.ContainsFunc(k.periods, func(p Period) bool { return p.ID == id }) {
		return k.newID(key, now.Add(time.Nanosecond))
	}
	return id
}

func (k *Keeper) open(key string) int {
	return slices.IndexFunc(k.periods, func(p Period) bool { return p.Key == key && p.End.IsZero() && !p.Unsure })
}

func (k *Keeper) unsure() int {
	return slices.IndexFunc(k.periods, func(p Period) bool { return p.Unsure })
}

// savePeriods is tried again at each check: until it works, a restart knows no start.
func (k *Keeper) savePeriods() {
	if !k.unsaved {
		return
	}
	if err := k.write(periodsFile, file{Periods: k.periods, Rights: k.rights, Facts: k.facts}); err != nil {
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
	var held file
	if err == nil {
		err = json.Unmarshal(raw, &held)
	}
	if err != nil {
		kept, keepErr := durable.Keep(path)
		lg.Error(fmt.Sprintf(logPeriods, path, errors.Join(err, keepErr), kept))
		return
	}
	k.periods = held.Periods
	maps.Copy(k.rights, held.Rights)
	maps.Copy(k.facts, held.Facts)
	for name := range k.facts {
		k.heard[name] = time.Now().UTC()
	}
}

func (k *Keeper) write(name string, content any) error {
	err := durable.MakeDir(filepath.Dir(k.cfg.Dir), k.cfg.Dir)
	if err != nil {
		return err
	}
	return durable.WriteFile(filepath.Join(k.cfg.Dir, name), func(w io.Writer) error { return json.NewEncoder(w).Encode(content) })
}
