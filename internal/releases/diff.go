package releases

import (
	"crypto/hmac"
	"crypto/sha256"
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

// Diff lists what a write changed outside status. Values never reach the changes, only their hashes do.
func Diff(prev, next *unstructured.Unstructured) ([]Change, []Value, bool) {
	d := &Differ{secret: kindOf(prev, next) == SecretKind}
	d.walk(emptyString, content(prev), content(next))
	return d.changes, d.values, d.cut
}

func kindOf(prev, next *unstructured.Unstructured) string {
	if next != nil {
		return next.GetKind()
	}
	return prev.GetKind()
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

func (d *Differ) walk(path string, before, after any) {
	if d.cut || reflect.DeepEqual(before, after) {
		return
	}
	a, aMap := asMap(before)
	b, bMap := asMap(after)
	if !aMap || !bMap {
		d.leaf(path, before, after)
		return
	}
	for _, k := range keysOf(a, b) {
		va, inA := a[k]
		vb, inB := b[k]
		child := join(path, k)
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

func (d *Differ) side(path, op string, v any) {
	if m, ok := asMap(v); ok && len(m) > none {
		for _, k := range keysOf(m, nil) {
			d.side(join(path, k), op, m[k])
		}
		return
	}
	c := Change{Path: path, Op: op}
	if op == OpAdd {
		c.New = d.keep(path, v)
	} else {
		c.Old = d.keep(path, v)
	}
	d.add(c)
}

func (d *Differ) leaf(path string, before, after any) {
	d.add(Change{Path: path, Op: OpChange, Old: d.keep(path, before), New: d.keep(path, after)})
}

func (d *Differ) add(c Change) {
	if len(d.changes) == MaxFieldPaths {
		d.cut = true
		return
	}
	d.changes = append(d.changes, c)
}

// A Secret is listed by key name only; elsewhere a likely secret is marked and its value goes nowhere.
func (d *Differ) keep(path string, v any) string {
	if d.secret || d.cut {
		return emptyString
	}
	text := render(v)
	if LikelySecret(path, text) {
		return mask
	}
	if len(text) > MaxValueBytes {
		text = text[:MaxValueBytes]
	}
	val := NewValue(text)
	d.values = append(d.values, val)
	return val.Hash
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
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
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
