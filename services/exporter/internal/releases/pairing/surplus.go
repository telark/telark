package pairing

import (
	"container/heap"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// surplus finds what the audit log proves and the watch never delivered: versions nobody saw, and writes without one.
func (d *decision) surplus() {
	if d.engine.opts.Replay && len(d.group.writes) == none {
		return
	}
	extra := d.extra()
	for _, w := range d.group.writes {
		if !w.past && !w.at.After(d.mark) && d.engine.passed(d.stream, w.at) && d.unknown(w.uid, w.link.previous) {
			d.miss(w.uid, w.link.previous, nil)
		}
	}
	for _, uid := range slices.Sorted(maps.Keys(d.missing)) {
		d.tellMissing(uid, len(extra[uid]))
	}
	for _, uid := range slices.Sorted(maps.Keys(extra)) {
		for _, in := range extra[uid] {
			d.tell(in.row(), in, in)
		}
	}
	d.tellDeletes()
}

// extra collects the events no write is left for, and notes each version they name.
func (d *decision) extra() map[string][]*event {
	extra := map[string][]*event{}
	for _, in := range d.group.events {
		if !d.expected(in) {
			continue
		}
		d.unseen(in)
		if d.unanswered(in) {
			extra[in.uid] = append(extra[in.uid], in)
		}
	}
	return extra
}

// expected reports whether the watch must have shown by now what an event did.
func (d *decision) expected(in *event) bool {
	if in.past || slices.ContainsFunc(d.group.counted, func(p period) bool { return p.during(in) }) {
		return false
	}
	return d.engine.ripe(d.stream, in) && d.stream.covers(in) && !d.engine.overload.holds(in.Stage)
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
	id := in.uid + rowVersion + in.Version
	switch {
	case in.ended():
		// Its version is the deletion's, which tellDeletes looks for.
	case in.made() && d.stream.missed(id, in):
		d.group.lost[id] = struct{}{}
		d.miss(in.uid, in.Version, in)
	case d.unknown(in.uid, in.Version):
		var maker *event
		if in.made() {
			maker = in
		}
		d.miss(in.uid, in.Version, maker)
	default:
	}
	// A retried request's first value may be a stale cached version, never one the watch missed.
	if in.Policy != nil && !in.flagged && d.unknown(in.uid, in.Policy.Old) {
		d.miss(in.uid, in.Policy.Old, nil)
	}
}

// made reports a request that may have written the version it was answered with.
func (in *event) made() bool {
	return !in.noop && !in.Gone && (in.Policy == nil || in.flagged || in.Policy.Old != in.Version)
}

// unanswered is a request without a response body that surely wrote, and no write is left for it.
func (d *decision) unanswered(in *event) bool {
	if _, taken := d.taken[in]; taken || !in.wrote() || d.keyed(in) {
		return false
	}
	if in.kind == kindCreate {
		return len(d.names[in.uid]) == none || d.stream.missed(in.uid, in)
	}
	// A final write keeps what it took; what finished a deletion is never taken.
	return !slices.ContainsFunc(d.group.writes, func(w *write) bool {
		return w.frozen && w.finishes() && w.uid == in.uid && w.link.previous == in.Policy.Old
	})
}

// wrote is true for a create or an update that the policy alone shows to have written.
func (in *event) wrote() bool {
	return in.Policy != nil && in.Version == noText && in.uid != noText && !in.Gone && !in.flagged && !in.noop && !in.failed() &&
		(in.kind == kindCreate || in.kind == kindUpdate)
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
			// That event has its own row, also once it is let go of.
			if id := uid + rowVersion + version; d.group.issued[id] == noText {
				d.group.issued[id] = signOf(&model.Verdict{Outcome: model.OutcomeWithdrawn})
			}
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
			d.rows[len(d.rows)-one].verdict.Candidates = usersOf(makers)
			continue
		}
		d.tell(uid+rowVersion+version, sure, sure)
	}
}

// tell adds a watch gap. by names the author, proof only the event that proves the write existed.
func (d *decision) tell(id string, proof, by *event) {
	v := model.Verdict{Row: id, Outcome: model.OutcomeWatchGap}
	if proof != nil {
		evidence(&v, nil, proof)
		v.Notes = d.stream.notes(proof)
	}
	if by != nil {
		v.Author, v.Via = by.User, by.Via
	} else if proof != nil {
		v.Candidates = []string{proof.User}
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
		first := slices.IndexFunc(d.index.uid[uid], func(in *event) bool { return in.deleted(start) && d.expected(in) })
		if first < none {
			continue
		}
		in := d.index.uid[uid][first]
		var by *event
		if in.kind == kindDelete && !start {
			by = in
		}
		d.tell(uid+rowVersion+rowDeleted, in, by)
	}
}

// deleted reports a request that surely ended an object, or began to if nobody had before.
func (in *event) deleted(started bool) bool {
	if in.failed() {
		return false
	}
	return in.Gone && in.item == nil || in.ended() || !started && (in.kind == kindBulk || in.kind == kindDelete && in.Version == noText)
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
		if !d.quiet(r) {
			d.engine.emit(r, d.group)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(d.group.issued)) {
		if _, still := told[id]; !still && !d.settled(id) {
			d.engine.emit(row{id: id, verdict: model.Verdict{Row: id, Outcome: model.OutcomeWithdrawn}}, d.group)
		}
	}
}

// quiet rows are status-only writes, which go into a count, and a gap whose proof was let go of: it stays as it was told.
func (d *decision) quiet(r row) bool {
	_, before := d.group.issued[r.id]
	if r.write == nil {
		return before && r.verdict.Audit == noText
	}
	return r.write.record != nil && r.write.link.statusOnly && counted(r.verdict.Outcome) && !before && d.engine.loaded[r.id] == nil
}

// Status-only writes are counted by the hour; one that shows a gap always gets its own row.
func counted(outcome string) bool {
	return outcome == model.OutcomeProven || outcome == model.OutcomeApproximate || outcome == model.OutcomeNotVerified
}

// settled rows belong to writes no longer judged here, or to events since dropped: a gap is only taken back once explained.
func (d *decision) settled(id string) bool {
	for _, w := range d.group.writes {
		if w.row() == id {
			return w.frozen || w.at.After(d.mark)
		}
	}
	if strings.HasPrefix(id, rowAudit) {
		return !slices.ContainsFunc(d.group.events, func(in *event) bool { return in.row() == id && d.engine.ripe(d.stream, in) })
	}
	return d.unchanged(id)
}

// unchanged reports that nothing new is known of a version or a deletion the watch missed.
func (d *decision) unchanged(id string) bool {
	uid, version, _ := strings.Cut(id, rowVersion)
	// After a restart the watch has to pass an event again before it says anything about it.
	if slices.ContainsFunc(d.index.uid[uid], func(in *event) bool { return !d.engine.ripe(d.stream, in) }) {
		return true
	}
	if version == rowDeleted {
		start, end := d.ending(uid)
		asked := func(in *event) bool { return in.kind == kindDelete || in.kind == kindBulk }
		return !end && (!start || !slices.ContainsFunc(d.index.uid[uid], asked))
	}
	if _, lost := d.group.lost[id]; lost || d.stream.listing(func(o releases.Object) bool { return o.UID == uid && o.Version == version }) {
		return true
	}
	_, missing := d.missing[uid][version]
	return d.unknown(uid, version) && !missing
}

func (e *Engine) emit(r row, g *group) {
	v := r.verdict
	v.Row = r.id
	sign := signOf(&v)
	told, changed := e.compared(r, g, sign)
	if !changed || !e.opts.Live && !e.opts.Replay && r.write != nil {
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

// compared reports whether a row was told before, and whether it now says something else.
func (e *Engine) compared(r row, g *group, sign string) (told, changed bool) {
	before, told := g.issued[r.id]
	g.issued[r.id] = sign
	if told && before == sign {
		return told, false
	}
	stored := e.loaded[r.id]
	if e.opts.Replay {
		return stored != nil, e.revises(r, stored, before, sign)
	}
	if told || stored == nil {
		return told, true
	}
	delete(e.loaded, r.id)
	return true, signOf(stored) != sign
}

// revises reports a row the late events of a replay changed. What was pieced together otherwise than when it was first
// judged proves nothing, and neither does what an import does not hold.
func (e *Engine) revises(r row, stored *model.Verdict, before, sign string) bool {
	if !explained(r.verdict.Outcome) {
		return stored != nil && requested(&r.verdict, stored)
	}
	if stored == nil {
		return r.verdict.Outcome != model.OutcomeWithdrawn
	}
	was := signOf(stored)
	// A guess by the count gives way to an exact key, whatever the replay would have guessed.
	guessed := stored.Basis == model.BasisCount
	exact := guessed && r.verdict.Outcome == model.OutcomeProven
	if guessed && r.verdict.Basis == model.BasisCount && !e.adds(&r.verdict, stored) {
		return false
	}
	return was != sign && (was == before || exact || !explained(stored.Outcome))
}

// requested reports that it is now known who asked for a deletion, though not who ended it.
func requested(v, stored *model.Verdict) bool {
	return stored.Outcome == v.Outcome && stored.Requester == noText && v.Requester != noText
}

// adds reports whether a guess by the count holds something of a late event, not only another share of the events known before.
func (e *Engine) adds(v, stored *model.Verdict) bool {
	return slices.ContainsFunc(e.late, func(in *model.Event) bool {
		return in.ID == v.Audit || slices.Contains(v.Candidates, in.User) && !slices.Contains(stored.Candidates, in.User)
	})
}

func explained(outcome string) bool {
	return outcome != model.OutcomeAuditGap && outcome != model.OutcomeNotVerified && outcome != model.OutcomeOverload
}

func signOf(v *model.Verdict) string {
	return strings.Join(append([]string{v.Outcome, v.Author, v.Via, v.Requester}, v.Candidates...), slash)
}

// trim freezes what is old enough and lets go of it once no event can name it anymore.
func (d *decision) trim() {
	e, g := d.engine, d.group
	horizon := e.horizon()
	for _, w := range g.writes {
		if !w.frozen && w.result.Outcome != noText && !w.at.After(horizon) {
			w.frozen = true
			e.tally(g, w)
		}
	}
	d.release(horizon)
	if len(g.writes) == none && len(g.events) == none && !g.held.After(horizon) {
		if t, ok := d.stream.tips[g.key.name]; ok && g.base[t.UID] != nil {
			t.Requester = g.base[t.UID].requester
			d.stream.tips[g.key.name] = t
		}
		delete(e.groups, g.key)
		return
	}
	heap.Push(&e.kept, due{at: g.revisit(e.heard, e), group: g})
}

func (d *decision) release(horizon time.Time) {
	e, g := d.engine, d.group
	before := len(g.writes) + len(g.events)
	g.events = slices.DeleteFunc(g.events, func(in *event) bool { return d.done(in, horizon) })
	last := horizon.Add(-e.margin() - e.margin())
	// An event kept for a late watch may still name an old write.
	for _, in := range g.events {
		if oldest := in.Stage.Add(-e.margin()); oldest.Before(last) {
			last = oldest
		}
	}
	needed := g.named()
	held, replaced := map[string]struct{}{}, map[string]struct{}{}
	for _, w := range g.writes {
		held[w.row()], replaced[w.replaces()] = struct{}{}, struct{}{}
	}
	g.writes = slices.DeleteFunc(g.writes, func(w *write) bool {
		_, named := needed[w.row()]
		// Two clocks may put a write before the one it replaced, which has to go first.
		_, follows := held[w.replaces()]
		gone := w.frozen && !named && !follows && !w.at.After(last) && e.passed(d.stream, w.at)
		if gone {
			delete(held, w.row())
			delete(replaced, w.replaces())
			g.forget(w, replaced)
			e.remember(w)
		}
		return gone
	})
	e.keys -= before - len(g.writes) - len(g.events)
}

// named are the versions the held events name. Where the API server's clock is far ahead, these are older than the events.
func (g *group) named() map[string]struct{} {
	rows := map[string]struct{}{}
	for _, in := range g.events {
		rows[in.uid+rowVersion+in.Version] = struct{}{}
		if in.Policy != nil {
			rows[in.uid+rowVersion+in.Policy.Old] = struct{}{}
		}
	}
	return rows
}

// proving reports an event that a write not final yet rests on, however old the API server's clock says it is.
func (d *decision) proving(in *event) bool {
	return slices.ContainsFunc(d.group.writes, func(w *write) bool {
		return !w.frozen && slices.ContainsFunc(d.claims[w], func(c claim) bool { return c.event == in && c.level > levelLoose })
	})
}

func (d *decision) done(in *event, horizon time.Time) bool {
	if d.proving(in) {
		return false
	}
	if w, taken := d.taken[in]; taken && !in.shared() {
		// It may also be a possible maker of a later write that is still judged.
		return w.frozen && !in.Stage.After(horizon.Add(-d.engine.margin())) && d.engine.ripe(d.stream, in)
	}
	young := func(in *event) bool {
		return in.Stage.After(horizon.Add(-d.engine.margin())) || !d.engine.ripe(d.stream, in)
	}
	// All who may have made a missing version go together, or its row would lose some of them.
	if young(in) || slices.ContainsFunc(d.missing[in.uid][in.Version], young) {
		return false
	}
	if _, told := d.group.issued[in.row()]; !told && !in.noop && in.uid == noText {
		d.engine.unmatched++
	}
	return true
}

func (w *write) replaces() string { return w.uid + rowVersion + w.link.previous }

// forget keeps the newest version let go of, which the next write replaces, and those replaced by a write still held.
func (g *group) forget(w *write, replaced map[string]struct{}) {
	k := g.learn(w.uid, noText, w.at)
	// A list may have shown a newer one, which the next write replaces.
	maps.DeleteFunc(k.versions, func(version string, at time.Time) bool {
		_, needed := replaced[w.uid+rowVersion+version]
		return !needed && !at.After(w.at)
	})
	k.versions[w.version] = w.at
	k.ending = k.ending || w.marked
	k.deleted = k.deleted || w.event == releases.EventDeleted
	if w.deleteStart {
		k.requester = w.result.Author
	}
	delete(g.issued, w.row())
}

// revisit is when this group next has something to let go of.
func (g *group) revisit(mark time.Time, e *Engine) time.Time {
	next := mark.Add(e.opts.Keep)
	for _, w := range g.writes {
		at := w.at
		if !at.After(mark) {
			at = at.Add(e.opts.Keep)
		}
		if w.frozen {
			at = at.Add(e.margin() + e.margin())
		}
		if at.After(mark) && at.Before(next) {
			next = at
		}
	}
	return next
}
