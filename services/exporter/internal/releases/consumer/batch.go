package consumer

import (
	"context"
	"slices"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/restore"
)

// Progress records get no entry: the engine alone keeps how far a producer has come.
var entryOf = map[string]string{
	releases.KindWrite: model.EntryWrite, releases.KindOpen: model.EntryStream, releases.KindClose: model.EntryStream,
	releases.KindLoss: model.EntryStream, releases.KindScope: model.EntryScope, releases.KindPolicy: model.EntryPolicy,
}

func valid(rec *releases.Record) bool {
	if rec.Producer == noText || rec.Seq == none || rec.At.IsZero() {
		return false
	}
	switch rec.Kind {
	case releases.KindWrite:
		return rec.Write != nil && rec.Write.UID != noText && rec.Write.Version != noText
	case releases.KindScope:
		return rec.Scope != nil
	case releases.KindPolicy:
		return rec.Policy != nil
	default:
		return rec.Kind != noText
	}
}

// add takes a record, unless it was taken before.
func (c *Consumer) add(ctx context.Context, b *batch, rec *releases.Record) {
	if !c.engine.Fresh(rec) || rec.Seq <= b.newest[rec.Producer] {
		return
	}
	b.newest[rec.Producer] = rec.Seq
	c.epoch = max(c.epoch, rec.Epoch)
	vals := rec.Sealed()
	rec.Values = nil
	if c.cfg.Keys.Allow(ctx, rec, vals) != nil {
		vals = nil
	}
	in, told := input{record: rec}, false
	if rec.Kind == releases.KindOpen {
		// What its producer tells after a list says something new of the writes before it.
		clear(b.told)
	}
	if rec.Write != nil {
		vals, told = c.told(b, rec, vals)
	}
	switch {
	case told:
		// The entry of the other producer's record already says it.
	case rec.Write != nil && rec.Write.StatusOnly:
		b.journal.Writes = append(b.journal.Writes, rec)
		b.values = append(b.values, vals...)
	case entryOf[rec.Kind] != noText:
		in.entry = &model.Entry{Type: entryOf[rec.Kind], Record: rec}
		b.values = append(b.values, vals...)
	default:
		// It only says how far its producer has come.
	}
	b.inputs = append(b.inputs, in)
}

// told reports whether an entry of another record already says all of this one, and leaves out the values erased since that one. A
// value opens only through the record it came with, so the first values the exporter can open get a second entry of the write.
func (c *Consumer) told(b *batch, rec *releases.Record, vals []releases.Sealed) ([]releases.Sealed, bool) {
	key := writeKey{
		group: rec.Group, resource: rec.Resource, namespace: rec.Namespace, name: rec.Write.Name,
		uid: rec.Write.UID, version: rec.Write.Version, previous: rec.Write.Previous,
	}
	before, twice := b.told[key]
	if !twice && c.engine.Told(rec) {
		before, twice = c.engine.Telling(rec), true
	}
	if twice {
		vals = slices.DeleteFunc(vals, func(v releases.Sealed) bool {
			v.Epoch = min(v.Epoch, before.Epoch)
			return c.markers.Covers(&v.Place)
		})
		if len(vals) == none || !c.better(b, before.Ref, vals[none].KeyID) {
			return nil, true
		}
	}
	b.told[key] = before.With(rec)
	return vals, false
}

// better reports whether values under a key are worth more than the one stored. With an unknown key they are, if there is none.
func (c *Consumer) better(b *batch, ref, keyID string) bool {
	known, found := c.valueOf(b, ref)
	return !found || c.cfg.Keys.Holds(keyID) && !c.cfg.Keys.Holds(known.KeyID)
}

func (c *Consumer) valueOf(b *batch, ref string) (releases.Sealed, bool) {
	if i := slices.IndexFunc(b.values, func(v releases.Sealed) bool { return v.Hash == ref }); i >= none {
		return b.values[i], true
	}
	// One that cannot be read is as good as none.
	v, found, err := c.cfg.Values.Get(ref)
	return v, found && err == nil
}

// hear takes an event. One that is out of scope or late only tells the engine how far its input has come.
func (c *Consumer) hear(b *batch, ev *model.Event) {
	id := pairing.EventID(ev)
	if _, twice := b.heard[id]; twice || c.engine.Held(ev) {
		return
	}
	b.heard[id] = struct{}{}
	in := input{event: ev}
	switch {
	case !c.engine.InScope(ev):
	case c.engine.Late(ev):
		b.late = append(b.late, ev)
	case ev.Subresource == model.SubStatus:
		// The journal holds it once the engine took it.
	default:
		in.entry = &model.Entry{Type: model.EntryAudit, Event: ev}
	}
	b.inputs = append(b.inputs, in)
}

// enter takes a session, which the engine only remembers: it wrote nothing that could be paired.
func (c *Consumer) enter(b *batch, session *model.Access) {
	if !c.engine.Excluded(session.Namespace) && c.engine.Session(session, b.now) {
		b.sessions = append(b.sessions, model.Entry{Type: model.EntryAccess, Access: session})
	}
}

// keepValues comes first: a value stored twice does no harm, but one the ledger names and nobody has is lost.
// What is erased is left out only here, since an erase can come between two tries of a batch.
func (c *Consumer) keepValues(b *batch) error {
	b.values = slices.DeleteFunc(b.values, func(v releases.Sealed) bool { return c.markers.Covers(&v.Place) })
	return c.cfg.Values.Put(b.now, b.values)
}

func (c *Consumer) appendInputs(b *batch) error {
	var entries []model.Entry
	for _, in := range b.inputs {
		if in.entry != nil {
			entries = append(entries, *in.entry)
		}
	}
	periods, err := c.offered(b)
	if err != nil {
		return err
	}
	seqs, err := c.append(b, slices.Concat(entries, b.gaps, b.sessions, periods))
	if err != nil {
		return err
	}
	for _, entry := range periods {
		c.periods[keyOfPeriod(entry.Period)] = struct{}{}
	}
	for i := range b.inputs {
		if in := &b.inputs[i]; in.entry != nil {
			in.entry.Seq, seqs = seqs[none], seqs[one:]
		}
	}
	return nil
}

func (c *Consumer) judge(b *batch) error {
	for _, in := range b.inputs {
		var seq uint64
		if in.entry != nil {
			seq = in.entry.Seq
		}
		if in.record != nil {
			c.engine.Record(in.record, seq)
		} else {
			c.engine.Event(in.event, in.entry != nil)
		}
	}
	b.journal.Events = append(b.journal.Events, c.engine.Unstored()...)
	b.out = c.engine.Tick(b.now)
	return nil
}

func (c *Consumer) appendOutput(b *batch) error {
	_, err := c.append(b, b.out)
	return err
}

// amend pairs the late events of many cycles at once.
func (c *Consumer) amend(b *batch) error {
	b.out = nil
	late := slices.Concat(c.journal.held.Late, b.late)
	if len(late) == none || len(late) < lateEvents && b.now.Sub(c.amended) < lateInterval {
		return nil
	}
	all := c.journal.with(frame{Journal: b.journal})
	out, err := restore.Amend(c.cfg.Ledger, c.cfg.Pairing, since(all.Journal, c.engine.OpenSince()), late, b.now)
	if err != nil {
		return err
	}
	b.out, b.late, b.amended, c.amended = out, nil, true, b.now
	return nil
}

func (c *Consumer) save(b *batch) error {
	head, _ := c.cfg.Ledger.Head()
	last := c.journal.held
	idle := len(b.inputs) == none && !b.amended && last.Resume != nil && last.Resume.Seq == head
	if idle && b.now.Sub(last.At) < saveInterval {
		return nil
	}
	resume := c.engine.Resume(head)
	return c.journal.save(frame{
		At: b.now, Since: c.engine.OpenSince(), Resume: resume, Journal: b.journal, Amended: b.amended, Late: b.late,
	})
}

// append tells the gaps that ended first: once the ledger takes entries again, what it missed is over.
func (c *Consumer) append(b *batch, entries []model.Entry) ([]uint64, error) {
	all := slices.Clone(c.notes)
	for _, g := range c.missed {
		ended := *g
		if ended.End.IsZero() {
			ended.End = b.now
		}
		all = append(all, model.Entry{Type: model.EntryGap, Gap: &ended})
	}
	all = append(all, entries...)
	seqs, err := c.cfg.Ledger.Append(b.now, all)
	if err != nil {
		return nil, err
	}
	c.count(all)
	told := len(c.notes) + len(c.missed)
	c.notes, c.missed = nil, nil
	return seqs[told:], nil
}

func (c *Consumer) count(entries []model.Entry) {
	for i := range entries {
		switch entries[i].Type {
		case model.EntryWrite:
			c.writes.Add(one)
		case model.EntryGap:
			c.gaps.Add(one)
		default:
		}
	}
}
