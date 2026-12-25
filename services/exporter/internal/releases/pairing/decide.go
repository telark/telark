package pairing

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// evaluate judges everything still held of one object again. The result depends on what is held, not on the order it came in.
func (e *Engine) evaluate(g *group, mark time.Time) {
	d := &decision{
		engine: e, group: g, stream: e.stream(g.key.stream), mark: mark,
		names: map[string]map[string]struct{}{}, orphans: map[string][]*event{},
		index:  index{version: map[string][]*event{}, old: map[string][]*event{}, uid: map[string][]*event{}},
		claims: map[*write][]claim{}, taken: map[*event]*write{}, picks: map[*write]*event{},
		missing: map[string]map[string][]*event{},
	}
	d.learn()
	d.settleExact()
	d.settleLoose()
	for _, w := range g.writes {
		if !w.frozen && !w.at.After(mark) {
			d.judge(w)
		}
	}
	d.surplus()
	d.emit()
	d.trim()
}

func (d *decision) learn() {
	slices.SortStableFunc(d.group.events, func(a, b *event) int {
		return cmp.Or(a.Received.Compare(b.Received), cmp.Compare(a.ID, b.ID), cmp.Compare(a.order, b.order))
	})
	for uid, k := range d.group.base {
		for version := range k.versions {
			d.name(uid, version)
		}
	}
	for _, op := range d.stream.opens {
		if o, ok := op.objects[d.group.key.name]; ok {
			d.name(o.UID, o.Version)
		}
	}
	for _, w := range d.group.writes {
		d.name(w.uid, w.version)
		if d.engine.opts.Replay {
			d.name(w.uid, w.links[none].previous)
		}
	}
	for _, w := range d.group.writes {
		d.follow(w)
	}
	for _, in := range d.group.events {
		d.sort(in)
		d.keep(in)
		if in.Policy != nil && d.unknown(in.uid, in.Policy.Old) {
			d.orphans[in.uid] = append(d.orphans[in.uid], in)
		}
	}
}

// keep leaves an event with the write that took it once that write is final.
func (d *decision) keep(in *event) {
	if in.taken != nil && in.taken.frozen {
		d.taken[in] = in.taken
	} else {
		in.taken, in.picked = nil, false
	}
}

func (d *decision) name(uid, version string) {
	if d.names[uid] == nil {
		d.names[uid] = map[string]struct{}{}
	}
	if version != noText {
		d.names[uid][version] = struct{}{}
	}
}

// follow picks the link of the producer that missed least: a version another link leads back to is an older one.
func (d *decision) follow(w *write) {
	w.link, w.doubt = w.links[none], false
	for _, other := range w.links[one:] {
		if w.link.previous == noText || d.group.descends(w.uid, other.previous, w.link.previous) {
			w.link = other
		} else if other.previous != noText && !d.group.descends(w.uid, w.link.previous, other.previous) {
			w.doubt = true
		}
	}
}

func (g *group) descends(uid, version, ancestor string) bool {
	for i := len(g.writes) - one; i >= none; i-- {
		w := g.writes[i]
		if w.uid != uid || w.version != version {
			continue
		}
		for _, l := range w.links {
			if l.previous == ancestor {
				return true
			}
		}
		version = w.links[none].previous
	}
	return false
}

func (d *decision) settleExact() {
	for _, w := range d.group.writes {
		if w.frozen {
			continue
		}
		found := d.claimsOn(w)
		for _, c := range found {
			if c.level == levelExact && !d.contradicted(w, c.event) {
				d.taken[c.event], c.event.taken = w, w
			}
		}
		d.claims[w] = found
	}
}

// settleLoose gives each event to one write at most, earlier writes first, so a surplus of writes shows as lost events.
func (d *decision) settleLoose() {
	for _, w := range d.group.writes {
		if w.frozen || d.best(w) > levelLoose {
			continue
		}
		if !d.match(w, map[*event]struct{}{}) {
			d.borrow(w)
		}
	}
	for w, in := range d.picks {
		if !in.shared() {
			d.taken[in], in.taken, in.picked = w, w, true
		}
	}
}

func (d *decision) open(w *write, c claim) bool {
	owner, taken := d.taken[c.event]
	return !d.contradicted(w, c.event) && (!taken || owner == w)
}

func (d *decision) best(w *write) level {
	best := levelLoose
	for _, c := range d.claims[w] {
		if d.open(w, c) {
			best = max(best, c.level)
		}
	}
	return best
}

func (d *decision) match(w *write, seen map[*event]struct{}) bool {
	for _, c := range d.claims[w] {
		if _, tried := seen[c.event]; tried || !d.open(w, c) {
			continue
		}
		seen[c.event] = struct{}{}
		if c.event.shared() {
			d.picks[w] = c.event
			return true
		}
		holder := d.holder(c.event)
		if holder == nil || d.match(holder, seen) {
			d.picks[w] = c.event
			return true
		}
	}
	return false
}

func (d *decision) holder(in *event) *write {
	for w, held := range d.picks {
		if held == in {
			return w
		}
	}
	return nil
}

// shared events explain more than one write: a bulk delete many objects, one delete the start and the end.
func (in *event) shared() bool {
	return in.kind == kindBulk || in.kind == kindDelete && in.uid != noText
}

// borrow takes the latest create without a name that came before the write, which leaves the older ones to older writes.
func (d *decision) borrow(w *write) {
	if w.event != releases.EventAdded {
		return
	}
	var latest *event
	for _, in := range d.offered(w) {
		d.claims[w] = append(d.claims[w], claim{event: in, level: levelLoose, basis: model.BasisCount})
		if in.taken == w || in.taken == nil && (latest == nil || latest.taken == nil && in.Received.After(latest.Received)) {
			latest = in
		}
	}
	if latest != nil {
		latest.taken = w
		d.picks[w] = latest
	}
}

// offered are the creates without a name that may have made the write, also those another write took.
func (d *decision) offered(w *write) []*event {
	var out []*event
	for _, in := range d.stream.nameless {
		if d.precedes(in, w) && (in.taken == nil || in.taken == w || d.exchangeable(in)) {
			out = append(out, in)
		}
	}
	return out
}

// precedes reports a create of which only the time is known, and that time fits the write.
func (d *decision) precedes(in *event, w *write) bool {
	return in.uid == noText && !in.Received.After(w.at.Add(d.engine.opts.Skew))
}

// exchangeable is false when the write that took a create has no other to take: a create that succeeded made one object.
func (d *decision) exchangeable(in *event) bool {
	since := in.taken.at.Add(-d.engine.opts.Lag)
	return slices.ContainsFunc(d.stream.nameless, func(other *event) bool {
		return other != in && d.precedes(other, in.taken) && !other.Stage.Before(since)
	})
}

func (d *decision) judge(w *write) {
	v := model.Verdict{Row: w.row(), Write: w.seq, Record: w.record}
	open := slices.DeleteFunc(slices.Clone(d.claims[w]), func(c claim) bool { return !d.open(w, c) })
	best, picked := d.best(w), d.picks[w]
	switch {
	case best == levelExact:
		credit(&v, only(open, levelExact), model.OutcomeProven)
	case best == levelKeyed:
		credit(&v, pointed(w, open), model.OutcomeApproximate)
		if d.anonymous(w) {
			v.Author, v.Via = noText, noText
		}
	case picked != nil:
		v.Outcome, v.Candidates = model.OutcomeApproximate, d.possible(w)
		evidence(&v, open, picked)
	default:
		d.unexplained(&v, w)
	}
	if w.finishes() {
		v.Requester, v.Notes = d.requester(w.uid), append(v.Notes, model.NoteFinalizer)
	}
	// The last engine may have heard more of the input than this one yet.
	if w.stored != nil && (!w.at.After(d.engine.final) || v.Outcome == model.OutcomeNotVerified) {
		v = *w.stored
	}
	w.result = v
	if !w.past && !w.counted {
		d.rows = append(d.rows, row{id: v.Row, verdict: v, write: w})
	}
}

func (w *write) finishes() bool {
	return w.event == releases.EventDeleted && (w.terminating || w.marked)
}

// requester is who asked for the deletion, which is seldom who removed the last finalizer.
func (d *decision) requester(uid string) string {
	for _, w := range d.group.writes {
		if w.uid == uid && w.deleteStart {
			return w.result.Author
		}
	}
	if k, ok := d.group.base[uid]; ok {
		return k.requester
	}
	return noText
}

func only(claims []claim, wanted level) []claim {
	return slices.DeleteFunc(slices.Clone(claims), func(c claim) bool { return c.level != wanted })
}

// pointed adds to the keyed claims the loose ones that name the same version: each is a reason not to name an author.
func pointed(w *write, open []claim) []claim {
	return slices.DeleteFunc(slices.Clone(open), func(c claim) bool {
		return c.level == levelLoose && (c.event.Policy == nil || c.event.Policy.Old != w.link.previous)
	})
}

// anonymous holds when a claim alone cannot tell the writer from someone whose request changed nothing.
// Who removes the last finalizer finishes a deletion, but is not the one who asked for it.
func (d *decision) anonymous(w *write) bool {
	if w.finishes() {
		return true
	}
	if w.event != releases.EventModified || w.deleteStart {
		return false
	}
	refuted := slices.ContainsFunc(d.claims[w], func(c claim) bool {
		return c.level == levelExact && d.contradicted(w, c.event)
	})
	return refuted || w.link.bumped != one && !w.link.versionOnly
}

// credit names the author only when every claim that counts comes from one user.
func credit(v *model.Verdict, claims []claim, outcome string) {
	first := claims[none]
	v.Outcome, v.Author, v.Via = outcome, first.event.User, first.event.Via
	evidence(v, claims, first.event)
	users := claimants(claims)
	if len(users) > one || first.level == levelLoose {
		v.Outcome, v.Author, v.Via, v.Candidates = model.OutcomeApproximate, noText, noText, users
	} else if outcome == model.OutcomeApproximate {
		v.Candidates = users
	}
}

func claimants(claims []claim) []string {
	events := make([]*event, len(claims))
	for i, c := range claims {
		events[i] = c.event
	}
	return usersOf(events)
}

func usersOf(events []*event) []string {
	users := map[string]struct{}{}
	for _, in := range events {
		users[in.User] = struct{}{}
	}
	sorted := slices.Sorted(maps.Keys(users))
	return sorted[:min(len(sorted), maxNamed)]
}

func evidence(v *model.Verdict, claims []claim, in *event) {
	v.Audit, v.File = in.ID, in.Input == model.InputFile
	if !in.stored {
		v.Event = in.Event
	}
	for _, c := range claims {
		if c.event == in {
			v.Basis = c.basis
			if c.note != noText {
				v.Notes = append(v.Notes, c.note)
			}
			return
		}
	}
}

// possible lists who may have made the write; users of requests long past it are left out unless nobody else remains.
func (d *decision) possible(w *write) []string {
	return claimants(slices.DeleteFunc(slices.Clone(d.claims[w]), func(c claim) bool {
		if d.contradicted(w, c.event) || !d.open(w, c) && !c.event.picked {
			return true
		}
		return c.event != d.picks[w] && c.event.Stage.Before(w.at.Add(-d.engine.opts.Lag))
	}))
}

func (d *decision) unexplained(v *model.Verdict, w *write) {
	e := d.engine
	switch {
	case !e.opts.Live, e.first.IsZero(), w.at.Before(e.first.Add(-e.opts.Skew)):
		v.Outcome = model.OutcomeNotVerified
	case e.overload.holds(w.at) || e.overload.holds(w.at.Add(-e.opts.Lag)):
		v.Outcome = model.OutcomeOverload
	case w.at.After(e.heard):
		v.Outcome = model.OutcomeNotVerified
		// After a restart nothing was heard yet, which is no silence.
		e.silent = e.silent || !e.starting()
	default:
		v.Outcome = model.OutcomeAuditGap
	}
}
