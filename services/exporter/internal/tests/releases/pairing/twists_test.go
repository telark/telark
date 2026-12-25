package pairing_test

import (
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

const (
	dave = "dave"
	helm = "helm"

	// apart is how much the clocks of two replicas may differ without an effect.
	apart = 2 * time.Second
	// most is the largest number of records lost at once.
	most = 3
)

// twists are what a world has besides changes, delays and restarts. They have their own dice, so a kept world stays as it was.
type twists struct {
	dice

	// skew is how far the clock of the second replica is ahead.
	skew time.Duration
	// joins is a namespace left out at first, leaves one left out again for a while.
	joins, leaves bool
	lossy         bool
	finalizers    bool
	// answered worlds have requests without a policy key, and some of others that change nothing.
	answered bool
}

func twist(seed uint64) twists {
	if slices.Contains(kept, seed) {
		return twists{}
	}
	d := dice{rand.NewPCG(seed, seed+one)}
	flip := func() bool { return d.IntN(two) == none }
	return twists{dice: d, skew: d.between(-apart, apart), joins: flip(), leaves: flip(), lossy: flip(), finalizers: flip(), answered: flip()}
}

// scoped is what a process says of its scope: first when it starts, and when the namespace is left out or taken in again.
func (x twists) scoped(name string, at time.Duration, excluded ...string) []told {
	if !x.joins && !x.leaves {
		return nil
	}
	scope := &releases.Scope{Resources: []string{configMap}, Excluded: append([]string{elsewhere}, excluded...)}
	return []told{{name: name, at: at, rec: releases.Record{Kind: releases.KindScope, Scope: scope}}}
}

// leave ends the watch because the namespace is left out, if it is this time.
func (x twists) leave(name string, at time.Duration) []told {
	if !x.leaves || x.IntN(two) == none {
		return nil
	}
	return append(x.scoped(name, at, namespace), told{name: name, at: at, rec: releases.Record{Kind: releases.KindClose}})
}

// ending makes a deletion wait for a finalizer: it starts now, and the next change of the object ends it.
func (x twists) ending(in *releases.Write, old releases.Write, at time.Duration) {
	switch {
	case old.DeleteStart:
		in.Event, in.StatusOnly, in.Managers = releases.EventDeleted, false, nil
		in.DeletedAt, in.Terminating = old.DeletedAt, true
	case x.finalizers && in.Event == releases.EventDeleted && x.IntN(two) == none:
		in.Event, in.DeletedAt, in.DeleteStart = releases.EventModified, after(at), true
	default:
		// The object stays, or goes at once.
	}
}

// moves names the manager of a change, which is all that tells an answered request from one that changed nothing.
func (x twists) moves(in *releases.Write, at time.Duration) {
	if !x.answered || in.Event != releases.EventModified || in.DeleteStart || len(in.Managers) > none {
		return
	}
	by := bumped("")
	if in.StatusOnly {
		by.Subresource = model.SubStatus
	}
	by.Time = after(at).Truncate(time.Second)
	in.Managers = []releases.Manager{by}
}

// unkey leaves an event only what the answer says.
func (x twists) unkey(c *change, in *model.Event) {
	if !x.answered || c.write.Terminating || x.IntN(two) == none {
		return
	}
	c.answered = true
	in.Policy, in.UID = nil, c.write.UID
	if c.write.Event != releases.EventDeleted {
		in.Version = c.write.Version
	}
}

// idle adds a request of someone else that changed nothing, before the object changes again.
func (w *world) idle(c change) {
	x := w.twists
	if !x.answered || c.write.Event == releases.EventDeleted || x.IntN(inThree) > none {
		return
	}
	at, by := c.at+two*step, helm
	if x.IntN(two) == none {
		at, by = c.at+slow, manager
	}
	if slices.ContainsFunc(w.changes[c.version:], func(next change) bool { return next.write.UID == c.write.UID && next.at <= at+step }) {
		return
	}
	w.heard = append(w.heard, heard{at: at + step + x.between(none, slow), event: model.Event{
		ID: "idle-" + c.write.Version, Input: model.InputWebhook, Verb: model.VerbPatch, Code: http.StatusOK, User: dave, Manager: by,
		Name: c.write.Name, Namespace: namespace, UID: c.write.UID, Version: c.write.Version, Received: after(at), Stage: after(at + step),
	}})
}

// lose drops some records in a row, after which the process lists again.
func (w *world) lose(name string, records []told) []told {
	x := w.twists
	if !x.lossy || len(records) <= most+two || x.IntN(two) == none {
		return records
	}
	from := one + x.IntN(len(records)-most-one)
	end := from + one + x.IntN(most)
	list := func(r told) bool { return r.rec.Kind != releases.KindWrite && r.rec.Kind != releases.KindProgress }
	if slices.ContainsFunc(records[from:end+one], list) {
		return records
	}
	at := records[end-one].at + time.Millisecond
	again := w.list(x.dice, name, releases.OpenLost, records[from-one].at, at)
	for range records[from:end] {
		again[none].lost++
	}
	// What the list shows is not told again.
	shown := func(r told) bool { return r.at <= at || r.rec.Write != nil && w.madeAt(r.rec.Write) <= at }
	return slices.Concat(records[:from], again, slices.DeleteFunc(slices.Clone(records[end:]), shown))
}

func (w *world) madeAt(in *releases.Write) time.Duration {
	version, _ := strconv.Atoi(in.Version)
	return w.changes[version-one].at
}

// shift moves the clock of a replica, but not when its records arrive.
func (w *world) shift(replica string, by time.Duration) {
	for i := range w.records {
		r := &w.records[i]
		if !strings.HasPrefix(r.name, replica) {
			continue
		}
		r.at, r.late = r.at+by, r.late-by
		if !r.rec.Since.IsZero() {
			r.rec.Since = r.rec.Since.Add(by)
		}
		for j := range r.rec.Through {
			r.rec.Through[j].Through = r.rec.Through[j].Through.Add(by)
		}
	}
}
