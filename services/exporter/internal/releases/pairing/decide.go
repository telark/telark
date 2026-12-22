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
		if in.Policy != nil && d.unknown(in.uid, in.Policy.Old) {
			d.orphans[in.uid] = append(d.orphans[in.uid], in)
		}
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
		switch {
		case other.previous == w.link.previous:
		case w.link.previous == noText, d.descends(w.uid, other.previous, w.link.previous):
			w.link = other
		case other.previous != noText && !d.descends(w.uid, w.link.previous, other.previous):
			w.doubt = true
		}
	}
}

func (d *decision) descends(uid, version, ancestor string) bool {
	for i := len(d.group.writes) - one; i >= none; i-- {
		w := d.group.writes[i]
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
			if c.level == levelExact && !contradicted(w, c.event) {
				d.taken[c.event] = w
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
		d.taken[in] = w
	}
}

func (d *decision) open(w *write, c claim) bool {
	owner, taken := d.taken[c.event]
	return !contradicted(w, c.event) && (!taken || owner == w)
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
	for _, in := range d.stream.nameless {
		if in.uid != noText || in.taken != nil && in.taken != w || in.Received.After(w.at.Add(d.engine.opts.Skew)) {
			continue
		}
		if in.taken == w {
			latest = in
			break
		}
		if latest == nil || in.Received.After(latest.Received) {
			latest = in
		}
	}
	if latest != nil {
		latest.taken = w
		d.picks[w] = latest
		d.claims[w] = append(d.claims[w], claim{event: latest, level: levelLoose, basis: model.BasisCount})
	}
}

func (d *decision) judge(w *write) {
	v := model.Verdict{Row: w.row(), Write: w.seq, Record: w.record}
	open := slices.DeleteFunc(slices.Clone(d.claims[w]), func(c claim) bool { return !d.open(w, c) })
	best, picked := d.best(w), d.picks[w]
	switch {
	case best == levelExact:
		d.credit(&v, only(open, levelExact), model.OutcomeProven)
	case best == levelKeyed:
		d.credit(&v, d.pointed(w, open), model.OutcomeApproximate)
		if d.anonymous(w) {
			v.Author, v.Via = noText, noText
		}
	case picked != nil:
		v.Outcome, v.Candidates = model.OutcomeApproximate, d.possible(w, open)
		d.evidence(&v, open, picked)
	default:
		d.unexplained(&v, w, len(open) > none)
	}
	d.rows = append(d.rows, row{id: v.Row, verdict: v, write: w})
}

func only(claims []claim, wanted level) []claim {
	return slices.DeleteFunc(slices.Clone(claims), func(c claim) bool { return c.level != wanted })
}

// pointed adds to the keyed claims the loose ones that name the same version: each is a reason not to name an author.
func (d *decision) pointed(w *write, open []claim) []claim {
	return slices.DeleteFunc(slices.Clone(open), func(c claim) bool {
		return c.level == levelLoose && (c.event.Policy == nil || c.event.Policy.Old != w.link.previous)
	})
}

// anonymous holds when a claim alone cannot tell the writer from someone whose request changed nothing.
func (d *decision) anonymous(w *write) bool {
	if w.event != releases.EventModified || w.deleteStart {
		return false
	}
	refuted := slices.ContainsFunc(d.claims[w], func(c claim) bool {
		return c.level == levelExact && contradicted(w, c.event)
	})
	return refuted || w.link.bumped != one && !w.link.versionOnly
}

// credit names the author only when every claim that counts comes from one user.
func (d *decision) credit(v *model.Verdict, claims []claim, outcome string) {
	first := claims[none]
	v.Outcome, v.Author, v.Via = outcome, first.event.User, first.event.Via
	d.evidence(v, claims, first.event)
	users := usersOf(claims)
	if len(users) > one || first.level == levelLoose {
		v.Outcome, v.Author, v.Via, v.Candidates = model.OutcomeApproximate, noText, noText, users
	} else if outcome == model.OutcomeApproximate {
		v.Candidates = users
	}
}

func usersOf(claims []claim) []string {
	users := map[string]struct{}{}
	for _, c := range claims {
		users[c.event.User] = struct{}{}
	}
	sorted := slices.Sorted(maps.Keys(users))
	return sorted[:min(len(sorted), maxNamed)]
}

func (d *decision) evidence(v *model.Verdict, claims []claim, in *event) {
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
func (d *decision) possible(w *write, open []claim) []string {
	near := slices.DeleteFunc(slices.Clone(open), func(c claim) bool {
		return c.event != d.picks[w] && c.event.Stage.Before(w.at.Add(-d.engine.opts.Lag))
	})
	return usersOf(near)
}

func (d *decision) unexplained(v *model.Verdict, w *write, contended bool) {
	e := d.engine
	switch {
	case !e.opts.Live, e.first.IsZero(), w.at.Before(e.first.Add(-e.opts.Skew)):
		v.Outcome = model.OutcomeNotVerified
	case e.overload.holds(w.at) || e.overload.holds(w.at.Add(-e.opts.Lag)):
		v.Outcome = model.OutcomeOverload
	default:
		v.Outcome = model.OutcomeAuditGap
		if contended {
			v.Notes = []string{model.NoteCounted}
		}
		if w.at.After(e.position.Add(-e.opts.Wait)) {
			e.silent = true
		}
	}
}
