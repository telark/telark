package ledger

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// examine reads a segment as far as its chain holds. It fails only if the disk does: what is in the file is never an error.
func examine(r io.Reader, known head, starts []head) (probe, error) {
	lines := bufio.NewReaderSize(r, readBuffer)
	p := probe{valid: after(starts[none])}
	whole, printed := true, emptyHash
	for first := true; ; first = false {
		raw, err := lines.ReadBytes(newline)
		if failed := new(fs.PathError); errors.As(err, &failed) {
			return p, err
		}
		if err != nil {
			return p, nil
		}
		if first {
			p.valid = after(startOf(raw, starts))
			p.known = p.valid.end() == known
		}
		if whole && p.take(raw) {
			p.known = p.known || p.valid.end() == known
			continue
		}
		if whole {
			whole, printed = false, p.valid.Hash
		}
		printed = p.skim(printed, raw)
	}
}

func startOf(raw []byte, starts []head) head {
	for _, at := range starts {
		if _, _, err := parseLine(at, raw); err == nil {
			return at
		}
	}
	return starts[none]
}

func (p *probe) take(raw []byte) bool {
	e, hash, err := parseLine(p.valid.end(), raw)
	if err != nil {
		return false
	}
	p.valid.add(head{Seq: e.Seq, Hash: hash}, &e)
	p.size += int64(len(raw))
	p.lent = lend(p.lent, e.Type, int64(len(raw)))
	return true
}

// skim looks past the damage: a line whose hash follows the one before it still tells how far the file went.
func (p *probe) skim(prev string, raw []byte) string {
	printed, body, _ := bytes.Cut(bytes.TrimSuffix(raw, []byte{newline}), []byte(space))
	var e model.Entry
	if lineHash(prev, body) == string(printed) && json.Unmarshal(body, &e) == nil {
		p.last = max(p.last, e.Seq)
	}
	return string(printed)
}
