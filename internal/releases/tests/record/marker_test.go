package record

import (
	"testing"

	"github.com/telark/telark/internal/releases"
)

func TestMarkerCovers(t *testing.T) {
	const (
		field = "data.#a"
		point = 100
		other = "q"
	)
	place := releases.Place{Group: "g", Resource: "r", Namespace: "ns", Name: web, UID: "u", Version: v1, Path: field, Side: releases.SideNew}
	marker := releases.Marker{Group: "g", Resource: "r", Namespace: "ns", Name: web, UID: "u", Path: field, Epoch: point}
	for name, tc := range map[string]struct {
		change func(*releases.Marker, *releases.Place)
		want   bool
	}{
		"no epoch yet":                 {func(*releases.Marker, *releases.Place) {}, true},
		"the epoch before":             {func(_ *releases.Marker, p *releases.Place) { p.Epoch = point - one }, true},
		"the epoch of the erase":       {func(_ *releases.Marker, p *releases.Place) { p.Epoch = point }, false},
		"after, the old side":          {func(_ *releases.Marker, p *releases.Place) { p.Epoch, p.Side = point, releases.SideOld }, true},
		"after, the name":              {func(_ *releases.Marker, p *releases.Place) { p.Epoch, p.Side = point, releases.SideName }, true},
		"another group":                {func(_ *releases.Marker, p *releases.Place) { p.Group = "h" }, false},
		"another resource":             {func(_ *releases.Marker, p *releases.Place) { p.Resource = other }, false},
		"another namespace":            {func(_ *releases.Marker, p *releases.Place) { p.Namespace = other }, false},
		"another name":                 {func(_ *releases.Marker, p *releases.Place) { p.Name = other }, false},
		"another UID":                  {func(_ *releases.Marker, p *releases.Place) { p.UID = other }, false},
		"any UID":                      {func(m *releases.Marker, p *releases.Place) { m.UID, p.UID = "", other }, true},
		"another field":                {func(_ *releases.Marker, p *releases.Place) { p.Path = "data.#b" }, false},
		"a field that starts the same": {func(_ *releases.Marker, p *releases.Place) { p.Path = field + "b" }, false},
		"below the field":              {func(_ *releases.Marker, p *releases.Place) { p.Path = field + "[0].x" }, true},
		"a value that holds the field": {func(_ *releases.Marker, p *releases.Place) { p.Path = dataField }, true},
		"the whole object":             {func(m *releases.Marker, _ *releases.Place) { m.Path = "" }, true},
	} {
		mark, at := marker, place
		tc.change(&mark, &at)
		if got := mark.Covers(&at); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
