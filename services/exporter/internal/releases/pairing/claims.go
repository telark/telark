package pairing

import (
	"slices"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	// A loose claim says someone may have made the write, a keyed one that they named it, an exact one that they made it.
	levelLoose level = iota
	levelKeyed
	levelExact
)

func (d *decision) sort(in *event) {
	if in.Version != noText && in.kind != kindBulk {
		d.index.version[in.uid+rowVersion+in.Version] = append(d.index.version[in.uid+rowVersion+in.Version], in)
	}
	if in.Policy != nil && in.kind == kindUpdate {
		d.index.old[in.uid+rowVersion+in.Policy.Old] = append(d.index.old[in.uid+rowVersion+in.Policy.Old], in)
	}
	if in.uid != noText {
		d.index.uid[in.uid] = append(d.index.uid[in.uid], in)
	}
	if in.Version == noText && !in.Gone && !in.noop {
		d.index.loose = append(d.index.loose, in)
	}
}

func (d *decision) claimsOn(w *write) []claim {
	switch {
	case w.event == releases.EventAdded:
		return d.onCreate(w)
	case w.deleteStart:
		return d.onDeleteStart(w)
	case w.event == releases.EventDeleted:
		return d.onDelete(w)
	default:
		return d.onChange(w)
	}
}

func (d *decision) onCreate(w *write) []claim {
	var out []claim
	for _, in := range slices.Concat(d.index.version[w.row()], d.unnamed(w.uid)) {
		if in.kind == kindCreate && in.Version != noText {
			out = append(out, claim{event: in, level: levelExact, basis: model.BasisProduced})
		} else if in.kind == kindCreate {
			out = append(out, claim{event: in, level: exactUnless(in.flagged || in.failed()), basis: model.BasisReplaced, note: failure(in)})
		}
	}
	for _, in := range d.index.loose {
		if in.kind != kindCreate {
			continue
		}
		if in.Policy == nil || in.flagged {
			out = append(out, d.loose(w, in)...)
		} else if in.uid == w.uid {
			out = append(out, claim{event: in, level: exactUnless(in.failed()), basis: model.BasisReplaced, note: failure(in)})
		}
	}
	return out
}

func exactUnless(doubt bool) level {
	if doubt {
		return levelLoose
	}
	return levelExact
}

func failure(in *event) string {
	if in.failed() {
		return model.NoteFailedRequest
	}
	return noText
}

// unnamed finds a create whose event has a UID but no object name.
func (d *decision) unnamed(uid string) []*event {
	var out []*event
	for _, in := range d.stream.nameless {
		if in.uid == uid && uid != noText {
			out = append(out, in)
		}
	}
	return out
}

// loose keeps what could have happened before the write was seen: nothing else is known of such an event.
func (d *decision) loose(w *write, in *event) []claim {
	if in.Received.After(w.at.Add(d.engine.opts.Skew)) {
		return nil
	}
	return []claim{{event: in, level: levelLoose, basis: model.BasisCount, note: failure(in)}}
}

func (d *decision) onChange(w *write) []claim {
	var out []claim
	for _, in := range d.index.version[w.row()] {
		if c, ok := produced(w, in); ok {
			out = append(out, c)
		}
	}
	if w.link.versionOnly {
		out = append(out, d.rewrites(w)...)
	}
	for _, in := range slices.Backward(d.index.loose) {
		if len(out) >= maxOptions {
			break
		}
		if in.kind == kindUpdate || in.kind == kindDelete && w.terminating {
			out = append(out, d.replaced(w, in)...)
		}
	}
	return out
}

// produced judges an event that answered with the version of the write: a request that changed nothing does too.
func produced(w *write, in *event) (claim, bool) {
	c := claim{event: in, level: levelKeyed, basis: model.BasisProduced}
	switch {
	// A request that finished a deletion answers with the version before it, which is another one's.
	case in.noop || in.Gone || in.kind == kindCreate || in.kind == kindBulk:
		return c, false
	case in.kind == kindDelete:
		c.level = levelLoose
		return c, w.terminating
	case in.flagged:
		return c, w.doubt || w.link.previous == noText || in.Policy.Old == model.OldNone || in.fits(w.link.previous)
	case in.Policy == nil && !in.pinned():
		return c, true
	default:
		c.level = levelExact
		return c, true
	}
}

// rewrites are requests that changed nothing, yet made the API server store the object again.
func (d *decision) rewrites(w *write) []claim {
	var out []claim
	for _, in := range d.index.old[w.uid+rowVersion+w.link.previous] {
		if in.noop && in.Policy.Same && (in.Version == noText || in.Version == w.version) {
			out = append(out, claim{event: in, level: levelKeyed, basis: model.BasisReplaced, note: model.NoteRewrite})
		}
	}
	return out
}

// replaced judges an event without a response body, by the version it replaced if the policy recorded one.
func (d *decision) replaced(w *write, in *event) []claim {
	if in.Policy == nil {
		return d.unjudged(w, in)
	}
	switch {
	case in.uid != w.uid && in.Policy.Old != model.OldNone:
		return nil
	case in.flagged:
		// What a retried request recorded first is what it did not replace.
		if w.link.previous != noText && !w.followed(in) {
			return nil
		}
		return d.loose(w, in)
	case in.Policy.Old == w.link.previous && d.trusts(w, in):
		doubt := in.failed() || in.kind == kindDelete
		return []claim{{event: in, level: exactUnless(doubt), basis: model.BasisReplaced, note: failure(in)}}
	case in.Policy.Old == w.link.previous, d.unknown(in.uid, in.Policy.Old) && !d.trusts(w, in):
		return d.loose(w, in)
	}
	return nil
}

func (d *decision) unjudged(w *write, in *event) []claim {
	if in.pinned() && in.ObjectVersion != w.link.previous && !w.doubt {
		return nil
	}
	return d.loose(w, in)
}

// followed reports whether the last attempt of a retried request can have replaced the version before the write.
func (w *write) followed(in *event) bool {
	return w.doubt || in.Policy.Old != w.link.previous && in.fits(w.link.previous)
}

// trusts is false when a version is known to be missing where this write could have followed it.
func (d *decision) trusts(w *write, in *event) bool {
	if w.doubt || w.link.skipped || w.marked && !w.terminating && !w.deleteStart || d.unknown(w.uid, w.link.previous) {
		return false
	}
	skew := d.engine.opts.Skew
	return !slices.ContainsFunc(d.orphans[w.uid], func(o *event) bool {
		return !w.at.Before(o.Received.Add(-skew)) && !in.Received.After(o.Stage.Add(skew))
	})
}

func (d *decision) unknown(uid, version string) bool {
	if version == noText || version == noVersion || version == model.OldNone || uid == noText {
		return false
	}
	_, held := d.names[uid][version]
	return !held
}

func (d *decision) onDeleteStart(w *write) []claim {
	var out []claim
	for _, in := range d.index.uid[w.uid] {
		if c, ok := d.started(w, in); ok {
			out = append(out, c)
		}
	}
	return append(out, d.unkeyedDeletes(w)...)
}

func (d *decision) started(w *write, in *event) (claim, bool) {
	c := claim{event: in, level: levelKeyed, basis: model.BasisUID}
	switch {
	case in.kind != kindDelete:
		return c, in.kind == kindBulk
	case in.failed(), in.flagged:
		c.level, c.note = levelLoose, failure(in)
	case in.Version != noText && in.Version != w.version:
		return c, false
	case in.Policy == nil:
		return c, true
	case in.Policy.Old != w.link.previous:
		// With a version nobody knows it may still be the one; with any other it found the deletion under way.
		c.level = levelLoose
		return c, d.unknown(w.uid, in.Policy.Old)
	case in.Version == noText && !d.trusts(w, in):
		return c, true
	default:
		c.level, c.basis = levelExact, model.BasisReplaced
	}
	return c, true
}

func (d *decision) onDelete(w *write) []claim {
	var out []claim
	finishes := w.finishes()
	for _, in := range d.index.uid[w.uid] {
		c, ok := d.removal(w, in, finishes)
		if ok {
			out = append(out, c)
		}
	}
	out = append(out, d.unkeyedDeletes(w)...)
	if !finishes {
		return out
	}
	for _, in := range slices.Backward(d.index.loose) {
		if in.kind == kindUpdate && in.Policy == nil && len(out) < maxOptions {
			out = append(out, d.loose(w, in)...)
		}
	}
	return out
}

// removal never calls a finished deletion exact: requests racing to remove the last finalizer all report success.
func (d *decision) removal(w *write, in *event, finishes bool) (claim, bool) {
	c := claim{event: in, level: levelLoose, basis: model.BasisUID, note: failure(in)}
	switch {
	case in.failed():
		return c, in.kind == kindDelete || finishes
	case in.kind == kindBulk:
		// An item the list named is deleted by its UID, as a delete is; a single delete of it too makes two authors.
		c.level = levelKeyed
		if !finishes {
			c.level = levelExact
		}
		return c, true
	case in.kind == kindDelete && !finishes:
		if in.Version != noText {
			c.level = exactUnless(in.Version != w.version)
		} else {
			c.level = exactUnless(!in.Gone && !d.trusts(w, in))
		}
		return c, true
	case !finishes || in.kind == kindCreate:
		return c, false
	default:
		return d.finished(w, in, c)
	}
}

// ended reports a delete that was answered with the object itself, not on its way out: the version is that of its deletion.
func (in *event) ended() bool {
	return in.kind == kindDelete && in.Version != noText && in.DeletedAt.IsZero()
}

func (d *decision) finished(w *write, in *event, c claim) (claim, bool) {
	switch {
	case in.Gone:
		c.level = levelKeyed
		return c, true
	case in.Version != noText || in.Policy == nil:
		return c, false
	case in.flagged:
		return c, in.kind == kindDelete || w.followed(in)
	case in.kind == kindUpdate && in.Policy.Old == w.link.previous && !in.Policy.Same && d.trusts(w, in):
		c.level, c.basis = levelKeyed, model.BasisReplaced
		return c, true
	default:
		return c, in.kind == kindDelete || d.unknown(in.uid, in.Policy.Old)
	}
}

func (d *decision) unkeyedDeletes(w *write) []claim {
	var out []claim
	for _, in := range d.index.loose {
		if in.kind == kindDelete && in.uid == noText {
			out = append(out, d.loose(w, in)...)
		}
	}
	for _, in := range d.stream.bulk {
		if in.uid == w.uid {
			out = append(out, claim{event: in, level: levelKeyed, basis: model.BasisUID})
			continue
		}
		if !w.at.After(in.Stage.Add(d.engine.opts.Lag)) {
			out = append(out, d.loose(w, in)...)
		}
	}
	return out
}

// contradicted uses the one managedFields entry a write moved: whoever moved it has its name and was served in that second.
func (d *decision) contradicted(w *write, in *event) bool {
	if w.event != releases.EventModified || w.deleteStart || w.link.bumped != one || in.kind != kindUpdate {
		return false
	}
	m := w.link.manager
	if in.Manager != noText && in.Manager != m.Name || in.Subresource != m.Subresource {
		return true
	}
	if m.Time.IsZero() {
		// The API server writes no time for a manager's first scale: only a request made after the write was seen is surely another.
		return !in.replaced(w.link.previous) && in.Received.After(w.at.Add(d.engine.opts.Skew))
	}
	return m.Time.Before(in.Received.Truncate(time.Second)) || m.Time.After(in.Stage)
}

func (in *event) replaced(version string) bool {
	return in.Policy != nil && !in.flagged && in.Policy.Old == version
}
