package ledger

import (
	"maps"
	"slices"

	"github.com/telark/telark/internal/releases"
)

// Erased returns every marker the chain holds, and the highest epoch in it.
func (l *Ledger) Erased() (Markers, uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	all, epoch := Markers{}, uint64(none)
	for _, s := range l.segments() {
		all.Add(s.meta.Erased...)
		epoch = max(epoch, s.meta.Epoch)
	}
	return all, epoch
}

// Add merges only markers that another one includes, so what is covered stays the same.
func (m Markers) Add(more ...releases.Marker) {
	for _, marker := range more {
		at := object{group: marker.Group, resource: marker.Resource, namespace: marker.Namespace, name: marker.Name}
		if slices.ContainsFunc(m[at], func(old releases.Marker) bool { return includes(&old, &marker) }) {
			continue
		}
		left := slices.DeleteFunc(m[at], func(old releases.Marker) bool { return includes(&marker, &old) })
		m[at] = append(left, marker)
	}
}

func (m Markers) Covers(p *releases.Place) bool {
	at := object{group: p.Group, resource: p.Resource, namespace: p.Namespace, name: p.Name}
	return slices.ContainsFunc(m[at], func(marker releases.Marker) bool { return marker.Covers(p) })
}

func (m Markers) All() []releases.Marker { return slices.Concat(slices.Collect(maps.Values(m))...) }

// includes asks for the value of other that is hardest to cover: below its path, new, and from just before its epoch.
func includes(m, other *releases.Marker) bool {
	return m.Covers(&releases.Place{
		Group: other.Group, Resource: other.Resource, Namespace: other.Namespace, Name: other.Name, UID: other.UID,
		Path: other.Path + below, Side: releases.SideNew, Epoch: other.Epoch - one,
	})
}

func (m *manifest) erase(markers []releases.Marker) {
	for i := range markers {
		m.Epoch = max(m.Epoch, markers[i].Epoch)
	}
	m.Erased = append(m.Erased, markers...)
}

func (m *manifest) inherit(known *manifest) {
	all := Markers{}
	all.Add(known.Erased...)
	all.Add(m.Erased...)
	m.Epoch, m.Erased = max(m.Epoch, known.Epoch), all.All()
}
