package pairing

import (
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// surplus finds what the audit log proves and the watch never delivered: versions nobody saw, and writes without one.
func (d *decision) surplus() {
	if d.engine.opts.Replay && len(d.group.writes) == none {
		return
	}
	extra := map[string][]*event{}
	for _, in := range d.group.events {
		if !d.engine.ripe(d.stream, in) || !d.stream.covers(in) || d.engine.overload.holds(in.Stage) {
			continue
		}
		d.unseen(in)
		if d.unanswered(in) {
			extra[in.uid] = append(extra[in.uid], in)
		}
	}
	for _, w := range d.group.writes {
		if !w.frozen && !w.at.After(d.mark) && d.unknown(w.uid, w.link.previous) {
			d.miss(w.uid, w.link.previous, nil)
		}
	}
	for _, uid := range slices.Sorted(maps.Keys(d.missing)) {
		d.tellMissing(uid, len(extra[uid]))
	}
	for _, uid := range slices.Sorted(maps.Keys(extra)) {
		for _, in := range extra[uid] {
			d.tell(rowAudit+in.ID, in, in)
		}
	}
	d.tellDeletes()
}

func (d *decision) miss(uid, version string, by *event) {
	if d.missing[uid] == nil {
		d.missing[uid] = map[string][]*event{}
	}
	seen := d.missing[uid][version]
	if by != nil {
		seen = append(seen, by)
	}
	d.missing[uid][version] = seen
}

// unseen notes each version an event names that the watch never showed; only the answer's version is one it may have made.
func (d *decision) unseen(in *event) {
	if in.kind == kindBulk {
		if in.item != nil && d.unknown(in.uid, in.item.Version) {
			d.miss(in.uid, in.item.Version, nil)
		}
		return
	}
	if d.unknown(in.uid, in.Version) {
		var maker *event
		if !in.noop && !in.Gone {
			maker = in
		}
		d.miss(in.uid, in.Version, maker)
	}
	// A retried request's first value may be a stale cached version, never one the watch missed.
	if in.Policy != nil && !in.flagged && d.unknown(in.uid, in.Policy.Old) {
		d.miss(in.uid, in.Policy.Old, nil)
	}
}

// unanswered is a request without a response body that surely wrote, and no write is left for it.
func (d *decision) unanswered(in *event) bool {
	if in.Policy == nil || in.Version != noText || in.Gone || in.flagged || in.noop || in.failed() || in.uid == noText {
		return false
	}
	if _, taken := d.taken[in]; taken || d.keyed(in) || in.kind == kindDelete || in.kind == kindBulk {
		return false
	}
	if in.kind == kindCreate {
		return len(d.names[in.uid]) == none
	}
	return !slices.ContainsFunc(d.group.writes, func(w *write) bool {
		return w.frozen && w.uid == in.uid && w.link.previous == in.Policy.Old
	})
}

// keyed reports an event a write claims by its key: settleLoose never hands such a claim out, so it is not in taken.
func (d *decision) keyed(in *event) bool {
	for w, found := range d.claims {
		if slices.ContainsFunc(found, func(c claim) bool { return c.event == in && c.level == levelKeyed && d.open(w, c) }) {
			return true
		}
	}
	return false
}

func (d *decision) tellMissing(uid string, answered int) {
	for _, version := range slices.Sorted(maps.Keys(d.missing[uid])) {
		makers := d.missing[uid][version]
		if len(makers) == none && answered > none {
			answered--
			continue
		}
		var sure *event
		for _, in := range makers {
			if in.kind == kindCreate || in.pinned() || in.Policy != nil && !in.flagged {
				sure = in
			}
		}
		if sure == nil && len(makers) > none {
			d.tell(uid+rowVersion+version, makers[none], nil)
			continue
		}
		d.tell(uid+rowVersion+version, sure, sure)
	}
}

// tell adds a watch gap. by names the author, evidence only the event that proves the write existed.
func (d *decision) tell(id string, evidence, by *event) {
	v := model.Verdict{Row: id, Outcome: model.OutcomeWatchGap}
	if evidence != nil {
		d.evidence(&v, nil, evidence)
		v.Notes = d.stream.notes(evidence)
	}
	if by != nil {
		v.Author, v.Via = by.User, by.Via
	} else if evidence != nil {
		v.Candidates = []string{evidence.User}
	}
	d.rows = append(d.rows, row{id: id, verdict: v})
}

// tellDeletes finds deletions that succeeded on an object the watch still shows as whole. An object goes only once.
func (d *decision) tellDeletes() {
	for _, uid := range slices.Sorted(maps.Keys(d.index.uid)) {
		start, end := d.ending(uid)
		if end {
			continue
		}
		for _, in := range d.index.uid[uid] {
			if in.failed() || !d.engine.ripe(d.stream, in) || !d.stream.covers(in) || d.engine.overload.holds(in.Stage) {
				continue
			}
			ends := in.Gone && in.item == nil
			starts := in.kind == kindBulk || in.kind == kindDelete && in.Version == noText
			if !ends && (!starts || start) {
				continue
			}
			var by *event
			if in.kind == kindDelete && !start {
				by = in
			}
			d.tell(uid+rowVersion+rowDeleted, in, by)
			break
		}
	}
}

func (d *decision) ending(uid string) (start, end bool) {
	if k, ok := d.group.base[uid]; ok {
		start, end = k.ending, k.deleted
	}
	for _, w := range d.group.writes {
		if w.uid == uid {
			start = start || w.deleteStart || w.terminating || w.marked
			end = end || w.event == releases.EventDeleted
		}
	}
	return start, end
}

func (d *decision) emit() {
	told := map[string]struct{}{}
	for _, r := range d.rows {
		told[r.id] = struct{}{}
		if r.write != nil {
			r.write.result = r.verdict
		}
		if r.write != nil && r.write.record != nil && r.write.link.statusOnly && counted(r.verdict.Outcome) {
			if _, before := d.group.issued[r.id]; !before && d.engine.loaded[r.id] == noText {
				continue
			}
		}
		d.engine.emit(r, d.group)
	}
	for _, id := range slices.Sorted(maps.Keys(d.group.issued)) {
		if _, still := told[id]; !still && !d.settled(id) {
			d.engine.emit(row{id: id, verdict: model.Verdict{Row: id, Outcome: model.OutcomeWithdrawn}}, d.group)
		}
	}
}

// Status-only writes are counted by the hour; one that shows a gap always gets its own row.
func counted(outcome string) bool {
	return outcome == model.OutcomeProven || outcome == model.OutcomeApproximate || outcome == model.OutcomeNotVerified
}

// settled rows belong to writes no longer judged here, or to events since dropped.
func (d *decision) settled(id string) bool {
	for _, w := range d.group.writes {
		if w.row() == id {
			return w.frozen
		}
	}
	return !d.fresh(id)
}

func (d *decision) fresh(id string) bool {
	return d.group.issued[id] != noText && slices.ContainsFunc(d.group.events, func(in *event) bool {
		return id == rowAudit+in.ID || in.uid != noText && len(id) > len(in.uid) && id[:len(in.uid)] == in.uid
	})
}

func (e *Engine) emit(r row, g *group) {
	v := r.verdict
	v.Row = r.id
	sign := v.Outcome + slash + v.Author + slash + v.Via
	before, told := g.issued[r.id]
	if !told {
		before, told = e.loaded[r.id]
		delete(e.loaded, r.id)
	}
	g.issued[r.id] = sign
	if told && before == sign {
		return
	}
	if !e.opts.Live && r.write != nil {
		return
	}
	kind := model.EntryVerdict
	if told {
		kind, v.Cause = model.EntryAmend, model.CauseLate
		if v.File {
			v.Cause = model.CauseFile
		}
	}
	e.out = append(e.out, model.Entry{Type: kind, Verdict: &v})
}

// trim freezes what is old enough and lets go of it once no event can name it anymore.
func (d *decision) trim() {
	e, g := d.engine, d.group
	horizon := e.horizon()
	if horizon.IsZero() {
		return
	}
	for _, w := range g.writes {
		if !w.frozen && w.result.Outcome != noText && !w.at.After(horizon) {
			w.frozen = true
			e.tally(g, w)
		}
	}
	last := horizon.Add(-e.margin() - e.margin())
	before := len(g.writes) + len(g.events)
	g.writes = slices.DeleteFunc(g.writes, func(w *write) bool {
		gone := w.frozen && !w.at.After(last)
		if gone {
			g.forget(w)
		}
		return gone
	})
	g.events = slices.DeleteFunc(g.events, func(in *event) bool { return d.done(in, horizon) })
	e.keys -= before - len(g.writes) - len(g.events)
	if len(g.writes) == none && len(g.events) == none {
		delete(e.groups, g.key)
		return
	}
	e.schedule(g, g.revisit(horizon.Add(e.opts.Keep), e))
}

func (d *decision) done(in *event, horizon time.Time) bool {
	if w, taken := d.taken[in]; taken && !in.shared() {
		return w.frozen
	}
	if in.Stage.After(horizon.Add(-d.engine.margin())) {
		return false
	}
	if _, told := d.group.issued[rowAudit+in.ID]; !told && !in.noop && in.uid == noText {
		d.engine.unmatched++
	}
	return true
}

// forget keeps the newest version let go of: the next write replaces it.
func (g *group) forget(w *write) {
	k := g.learn(w.uid, noText, w.at)
	clear(k.versions)
	k.versions[w.version] = w.at
	k.ending = k.ending || w.marked
	k.deleted = k.deleted || w.event == releases.EventDeleted
	delete(g.issued, w.row())
}

// revisit is when this group next has something to let go of.
func (g *group) revisit(mark time.Time, e *Engine) time.Time {
	next := mark.Add(e.opts.Keep)
	for _, w := range g.writes {
		at := w.at.Add(e.opts.Keep)
		if w.frozen {
			at = at.Add(e.margin() + e.margin())
		}
		if at.After(mark) && at.Before(next) {
			next = at
		}
	}
	return next
}
