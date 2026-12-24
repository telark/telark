package pairing

import (
	"crypto/sha256"
	"encoding/base64"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

// Split takes the exec and attach sessions out of a batch: they write no object, so the engine never pairs them.
func Split(events []model.Event) (writes []model.Event, sessions []model.Access) {
	for i := range events {
		ev := &events[i]
		if !entersPod(ev) {
			writes = append(writes, *ev)
			continue
		}
		sessions = append(sessions, model.Access{
			ID: ev.ID, Input: ev.Input, Importer: ev.Importer, User: ev.User, Via: ev.Via, Subresource: ev.Subresource,
			Namespace: ev.Namespace, Pod: ev.Name, Container: ev.Container, Start: ev.Received, End: ev.Stage,
		})
	}
	return writes, sessions
}

func entersPod(ev *model.Event) bool {
	return ev.Group == noText && ev.Resource == model.ResourcePods && (ev.Subresource == model.SubExec || ev.Subresource == model.SubAttach)
}

// Session reports whether a session is new, and holds it from then on. It needs an access entry at that time if it is.
func (e *Engine) Session(in *model.Access, at time.Time) bool {
	key := digest(in.User, in.Via, in.Subresource, in.Namespace, in.Pod, in.Container, stamp(in.Start), stamp(in.End))
	held := e.sessions[in.ID]
	if slices.ContainsFunc(held, func(s session) bool { return s.Key == key }) {
		return false
	}
	if _, used := e.audits[in.ID]; used || len(held) > none {
		e.reused(in.ID, in.Start, in.End)
	}
	e.sessions[in.ID] = append(held, session{Key: key, At: at})
	return true
}

// recallSessions follows the ledger: what it pruned can come again as new.
func (e *Engine) recallSessions(entry *model.Entry) {
	if entry.Access != nil {
		e.Session(entry.Access, entry.At)
	}
	if entry.Prune == nil {
		return
	}
	maps.DeleteFunc(e.sessions, func(_ string, held []session) bool {
		return !slices.ContainsFunc(held, func(s session) bool { return !s.At.Before(entry.Prune.To) })
	})
}

// identify tells of an audit ID that another event already had. Events nobody stores can't be mistaken for each other.
func (e *Engine) identify(ev *model.Event) {
	if !e.loading && !e.opts.Replay && !e.InScope(ev) {
		return
	}
	if _, used := e.audits[ev.ID]; used || len(e.sessions[ev.ID]) > none {
		e.reused(ev.ID, ev.Received, ev.Stage)
	}
	e.audits[ev.ID] = latest(e.audits[ev.ID], ev.Stage)
}

func (e *Engine) reused(id string, start, end time.Time) {
	e.gap(&model.Gap{Kind: model.GapDuplicate, Audit: id, Start: start, End: end})
}

// row holds the audit ID and what tells its events apart, or a reused ID would hide one watch gap behind another.
func (in *event) row() string { return rowAudit + in.ID + rowVersion + EventID(in.Event) }

func stamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

// The decoder leaves no control character in a part, so no two lists of parts join to the same text.
func digest(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, lineBreak)))
	return base64.RawURLEncoding.EncodeToString(sum[:digestBytes])
}
