package releases

import (
	"encoding/hex"
	"encoding/json"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// Server-set metadata moves with every write and says nothing about what a person changed.
var serverMetadata = []string{"managedFields", "resourceVersion", "generation", "uid", "creationTimestamp", "selfLink"}

const lastApplied = "kubectl.kubernetes.io/last-applied-configuration"

// Diff lists what a write changed outside status. The changes hold no value and no name someone chose: those are in the
// texts, which Seal puts into the record.
func Diff(prev, next *unstructured.Unstructured, hashKey []byte) ([]Change, []Text, bool) {
	return (*Hiding)(nil).Diff(prev, next, hashKey)
}

// Diff also leaves out what the user hides, before a long value is cut: a match across the cut would be missed after it.
func (h *Hiding) Diff(prev, next *unstructured.Unstructured, hashKey []byte) ([]Change, []Text, bool) {
	last := next
	if last == nil {
		last = prev
	}
	d := &Differ{hashKey: hashKey, hiding: h, secret: last.GetKind() == SecretKind}
	d.walk(spot{kind: typeOf(last)}, content(prev), content(next))
	return d.changes, d.texts, d.cut
}

func content(u *unstructured.Unstructured) map[string]any {
	out := map[string]any{}
	if u == nil {
		return out
	}
	for k, v := range u.Object {
		if k != statusRoot && k != metadataRoot {
			out[k] = v
		}
	}
	if meta, ok := u.Object[metadataRoot].(map[string]any); ok {
		out[metadataRoot] = userMetadata(meta)
	}
	return out
}

func userMetadata(meta map[string]any) map[string]any {
	out := make(map[string]any, len(meta))
	for k, v := range meta {
		if slices.Contains(serverMetadata, k) {
			continue
		}
		out[k] = v
	}
	if notes, ok := out["annotations"].(map[string]any); ok {
		kept := make(map[string]any, len(notes))
		for k, v := range notes {
			if k != lastApplied {
				kept[k] = v
			}
		}
		out["annotations"] = kept
	}
	return out
}

func (d *Differ) walk(at spot, before, after any) {
	if d.cut || reflect.DeepEqual(before, after) {
		return
	}
	a, aMap := asMap(before)
	b, bMap := asMap(after)
	if !aMap || !bMap {
		d.add(at, OpChange, before, after)
		return
	}
	for _, k := range keysOf(a, b) {
		va, inA := a[k]
		vb, inB := b[k]
		child := d.child(at, k)
		switch {
		case !inA:
			d.side(child, OpAdd, vb)
		case !inB:
			d.side(child, OpRemove, va)
		default:
			d.walk(child, va, vb)
		}
	}
}

func (d *Differ) child(at spot, key string) spot {
	kind, known := fieldOf(at.kind, key)
	shown := key
	if !known {
		shown = HideKey(d.hashKey, key)
	}
	return spot{path: join(at.path, shown), plain: join(at.plain, key), hidden: at.hidden || !known, kind: kind}
}

func (d *Differ) side(at spot, op string, v any) {
	if m, ok := asMap(v); ok && len(m) > none {
		for _, k := range keysOf(m, nil) {
			d.side(d.child(at, k), op, m[k])
		}
		return
	}
	d.add(at, op, v, v)
}

func (d *Differ) add(at spot, op string, before, after any) {
	if len(d.changes) == MaxFieldPaths {
		d.cut = true
		return
	}
	c := Change{Path: at.path, Op: op}
	if op != OpAdd {
		c.NoOld = d.value(SideOld, at.plain, before)
	}
	if op != OpRemove {
		c.NoNew = d.value(SideNew, at.plain, after)
	}
	if at.hidden {
		c.NoName = d.keep(SideName, emptyString, at.plain)
	}
	d.changes = append(d.changes, c)
}

func (d *Differ) value(side, path string, v any) string {
	if d.secret {
		return WhySecret
	}
	return d.keep(side, path, render(v))
}

// keep takes a text of the change being added, or returns why it goes nowhere.
func (d *Differ) keep(side, path, text string) string {
	// The rest is never kept; the margin shows a token the cut would split.
	if seen := text[:min(len(text), MaxValueBytes+secretMargin)]; LikelySecret(path, seen) || d.hiding.hides(path, seen) {
		return WhySecret
	}
	if len(text) > MaxValueBytes {
		text = strings.ToValidUTF8(text[:MaxValueBytes], emptyString)
	}
	d.texts = append(d.texts, Text{change: len(d.changes), side: side, text: text})
	return emptyString
}

// Lists whose items all have distinct names compare by name, so an inserted container does not move the rest.
func asMap(v any) (map[string]any, bool) {
	switch t := v.(type) {
	case map[string]any:
		return t, true
	case []any:
		return named(t)
	default:
		return nil, false
	}
}

func named(items []any) (map[string]any, bool) {
	out := make(map[string]any, len(items))
	for i, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, false
		}
		name, ok := m[nameKey].(string)
		if !ok {
			name = strconv.Itoa(i)
		}
		out[pathOpen+name+pathClose] = item
	}
	return out, len(out) == len(items) && len(items) > none
}

func keysOf(a, b map[string]any) []string {
	keys := make([]string, none, len(a)+len(b))
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		if _, dup := a[k]; !dup {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

func join(path, key string) string {
	if path == emptyString || strings.HasPrefix(key, pathOpen) {
		return path + key
	}
	return path + pathDot + key
}

// Fingerprint is keyed: a plain hash of a short Secret value could be guessed from the ledger.
func Fingerprint(key []byte, u *unstructured.Unstructured) string {
	raw, err := json.Marshal(content(u))
	if err != nil {
		return emptyString
	}
	return hex.EncodeToString(mac(key, domainObject, raw))
}

// Unchanged reports a rewrite: the stored object differs from the last one in its version alone.
func Unchanged(prev, next *unstructured.Unstructured) bool {
	return reflect.DeepEqual(withoutVersion(prev), withoutVersion(next))
}

func withoutVersion(u *unstructured.Unstructured) map[string]any {
	out := make(map[string]any, len(u.Object))
	for k, v := range u.Object {
		out[k] = v
	}
	if meta, ok := u.Object[metadataRoot].(map[string]any); ok {
		m := make(map[string]any, len(meta))
		for k, v := range meta {
			if k != "resourceVersion" {
				m[k] = v
			}
		}
		out[metadataRoot] = m
	}
	return out
}
