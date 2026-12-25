package ledger

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

func lineHash(prev string, body []byte) string {
	sum := sha256.New()
	_, _ = io.WriteString(sum, prev)
	_, _ = sum.Write([]byte{newline})
	_, _ = sum.Write(body)
	return hex.EncodeToString(sum.Sum(nil))
}

func encode(prev head, now time.Time, entries []model.Entry) (batch, error) {
	b := batch{prev: prev, at: now.UTC(), lines: make([]head, none, len(entries))}
	at := prev
	for _, e := range entries {
		e.Seq, e.At = at.Seq+one, b.at
		body, err := json.Marshal(e)
		if err != nil {
			return batch{}, err
		}
		at = head{Seq: e.Seq, Hash: lineHash(at.Hash, body)}
		before := len(b.data)
		b.data = append(b.data, at.Hash+space...)
		b.data = append(append(b.data, body...), newline)
		b.lines, b.entries, b.sizes = append(b.lines, at), append(b.entries, e), append(b.sizes, int64(len(b.data)-before))
	}
	return b, nil
}

func (b batch) seqs() []uint64 {
	seqs := make([]uint64, len(b.lines))
	for i, line := range b.lines {
		seqs[i] = line.Seq
	}
	return seqs
}

// readChain checks every line against the one before it. ErrBroken marks a bad line, never a failed read.
func readChain(r io.Reader, at head, fn visit) error {
	lines := bufio.NewReaderSize(r, readBuffer)
	for {
		raw, err := lines.ReadBytes(newline)
		if errors.Is(err, io.EOF) {
			if len(raw) == none {
				return nil
			}
			return brokenAfter(at, errTorn)
		}
		if err != nil {
			return err
		}
		e, hash, err := parseLine(at, raw)
		if err != nil {
			return brokenAfter(at, err)
		}
		at = head{Seq: e.Seq, Hash: hash}
		if err := fn(e, hash, len(raw)); err != nil {
			return err
		}
	}
}

// readLoose stops without an error at the first line it can't read: the caller checks the chain afterwards.
func readLoose(r io.Reader, fn func(model.Entry) bool) error {
	lines := bufio.NewReaderSize(r, readBuffer)
	for {
		raw, err := lines.ReadBytes(newline)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		var e model.Entry
		_, body, _ := bytes.Cut(raw, []byte(space))
		if json.Unmarshal(body, &e) != nil || !fn(e) {
			return nil
		}
	}
}

func brokenAfter(at head, err error) error {
	return fmt.Errorf("%w after entry %d: %w", ErrBroken, at.Seq, err)
}

func parseLine(at head, raw []byte) (model.Entry, string, error) {
	var e model.Entry
	sum, body, ok := bytes.Cut(bytes.TrimSuffix(raw, []byte{newline}), []byte(space))
	if !ok {
		return e, string(sum), errFormat
	}
	hash := lineHash(at.Hash, body)
	if hash != string(sum) {
		return e, hash, errHash
	}
	// The error of the decoder could quote the line.
	if json.Unmarshal(body, &e) != nil {
		return e, hash, errFormat
	}
	if e.Seq != at.Seq+one {
		return e, hash, errSeq
	}
	return e, hash, nil
}

func after(h head) manifest {
	return manifest{First: h.Seq + one, Last: h.Seq, Prev: h.Hash, Hash: h.Hash}
}

func (m *manifest) add(line head, e *model.Entry) {
	at := e.At
	if m.Count == none {
		m.From, m.To = at, at
	}
	if at.Before(m.From) {
		m.From = at
	}
	if at.After(m.To) {
		m.To = at
	}
	m.Last, m.Hash = line.Seq, line.Hash
	m.Count++
	if e.Record != nil {
		m.Epoch = max(m.Epoch, e.Record.Epoch)
	}
	if e.Erase != nil {
		m.erase(e.Erase.Markers)
	}
	if e.Prune != nil {
		m.Pruned = e.Prune.LastSeq
		m.erase(e.Prune.Markers)
	}
}

func (m *manifest) start() head {
	return head{Seq: m.First - one, Hash: m.Prev}
}

func (m *manifest) end() head {
	return head{Seq: m.Last, Hash: m.Hash}
}

// end is where the next segment starts: behind what is lost, for a damaged one.
func (s *segment) end() head {
	if s.damage != nil {
		return s.damage.Next
	}
	return s.meta.end()
}

func (s *segment) from() time.Time {
	if s.damage != nil && s.meta.Count == none {
		return s.damage.Start
	}
	return s.meta.From
}

func (s *segment) to() time.Time {
	if s.damage != nil {
		return s.damage.End
	}
	return s.meta.To
}
