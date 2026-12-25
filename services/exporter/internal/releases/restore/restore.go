package restore

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/durable"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
)

const (
	none = 0

	indexFile = "pairing.json"
	separator = " "
)

var errEnd = errors.New("every wanted entry was read")

// Engine goes on where the last one stopped. An index that cannot be used only costs time: the whole ledger is read instead.
func Engine(
	l *ledger.Ledger, dir string, opts pairing.Options, from *pairing.Resume, journal pairing.Journal, now time.Time,
) (*pairing.Engine, error) {
	if index := read(dir); index != nil {
		if e, err := load(l, pairing.NewLoader(opts, now, index, from, journal), index); err == nil {
			return e, nil
		}
	}
	return load(l, pairing.NewLoader(opts, now, nil, from, journal), &pairing.Index{})
}

func load(l *ledger.Ledger, loader *pairing.Loader, index *pairing.Index) (*pairing.Engine, error) {
	err := l.ScanAfter(index.Seq, index.Hash, func(entry model.Entry, _ string) error {
		loader.Load(&entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return loader.Engine(), nil
}

// SaveIndex brings the index up to the entries before floor, the lowest one of a stored Resume.
func SaveIndex(l *ledger.Ledger, dir string, floor uint64) error {
	index := read(dir)
	err := save(l, dir, floor, index)
	if index != nil && errors.Is(err, ledger.ErrOtherChain) {
		return save(l, dir, floor, nil)
	}
	return err
}

func save(l *ledger.Ledger, dir string, floor uint64, index *pairing.Index) error {
	loader := pairing.NewLoader(pairing.Options{}, time.Time{}, index, &pairing.Resume{Floor: floor}, pairing.Journal{})
	var last pairing.Index
	if index != nil {
		last = *index
	}
	err := l.ScanAfter(last.Seq, last.Hash, func(entry model.Entry, hash string) error {
		if entry.Seq >= floor {
			return errEnd
		}
		loader.Load(&entry)
		last.Seq, last.Hash = entry.Seq, hash
		return nil
	})
	if err != nil && !errors.Is(err, errEnd) {
		return err
	}
	if last.Seq == none || index != nil && last.Seq == index.Seq {
		return nil
	}
	raw, err := json.Marshal(loader.Index(last.Seq, last.Hash))
	if err != nil {
		return err
	}
	if err := durable.MakeDir(filepath.Dir(dir), dir); err != nil {
		return err
	}
	return durable.WriteFile(filepath.Join(dir, indexFile), func(w io.Writer) error {
		_, err := io.WriteString(w, sum(raw)+separator+string(raw))
		return err
	})
}

// read returns nothing for a missing, torn or older index.
func read(dir string) *pairing.Index {
	raw, err := os.ReadFile(filepath.Join(filepath.Clean(dir), indexFile))
	if err != nil {
		return nil
	}
	hash, body, _ := bytes.Cut(raw, []byte(separator))
	var index pairing.Index
	if string(hash) != sum(body) || json.Unmarshal(body, &index) != nil || !index.Usable() {
		return nil
	}
	return &index
}

func sum(raw []byte) string {
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// Amend pairs events that came too late for the engine, or from a file, with what the ledger holds of their time.
// The journal is the one of the engine.
func Amend(l *ledger.Ledger, opts pairing.Options, journal pairing.Journal, late []*model.Event, now time.Time) ([]model.Entry, error) {
	if len(late) == none {
		return nil, nil
	}
	loader := pairing.NewReplay(opts, now, journal, late)
	err := l.Scan(none, func(entry model.Entry) error {
		loader.Load(&entry)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return loader.Amend(late, now), nil
}
