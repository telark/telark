package recorder

import (
	"bytes"
	"cmp"
	"reflect"
	"time"

	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/watch"
)

const (
	statusField    = "status"
	nextGeneration = 1
)

// describe turns one watch event into its record. prev is nil when the object's last version is not known.
func describe(kind watch.EventType, prev, next *unstructured.Unstructured, key []byte, hiding *releases.Hiding) (*releases.Write, []releases.Text) {
	w := &releases.Write{
		Name: next.GetName(), UID: string(next.GetUID()), Version: next.GetResourceVersion(), Event: string(kind),
		Created: next.GetCreationTimestamp().Time, Fingerprint: releases.Fingerprint(key, next),
	}
	deleted := next.GetDeletionTimestamp()
	if deleted != nil {
		w.DeletedAt = deleted.Time
	}
	w.Terminating = deleted != nil
	if prev == nil {
		w.Managers = touched(nil, next.GetManagedFields())
		return w, nil
	}
	w.Previous = prev.GetResourceVersion()
	before := prev.GetDeletionTimestamp() != nil
	if kind == watch.Modified {
		w.Terminating = before
		w.DeleteStart = deleted != nil && !before
	}
	if kind == watch.Deleted {
		return w, nil
	}
	var texts []releases.Text
	w.Changes, texts, w.Truncated = hiding.Diff(prev, next, key)
	w.Managers = touched(prev.GetManagedFields(), next.GetManagedFields())
	w.Skipped = prev.GetGeneration() > none && next.GetGeneration() > prev.GetGeneration()+nextGeneration
	w.VersionOnly = releases.Unchanged(prev, next)
	w.StatusOnly = len(w.Changes) == none && !w.DeleteStart && !w.VersionOnly &&
		!reflect.DeepEqual(prev.Object[statusField], next.Object[statusField])
	return w, texts
}

func touched(before, after []metav1.ManagedFieldsEntry) []releases.Manager {
	var out []releases.Manager
	for i := range after {
		e := &after[i]
		old := find(before, e)
		moved := old == nil || timeOf(e).After(timeOf(old))
		if !moved && sameFields(old, e) {
			continue
		}
		out = append(out, releases.Manager{
			Name: e.Manager, Operation: string(e.Operation), Subresource: e.Subresource, Time: timeOf(e),
			Bumped: moved && e.Manager != foldedManager,
		})
	}
	return out
}

func find(entries []metav1.ManagedFieldsEntry, like *metav1.ManagedFieldsEntry) *metav1.ManagedFieldsEntry {
	for i := range entries {
		e := &entries[i]
		if e.Manager == like.Manager && e.Operation == like.Operation && e.Subresource == like.Subresource &&
			e.APIVersion == like.APIVersion {
			return e
		}
	}
	return nil
}

func sameFields(a, b *metav1.ManagedFieldsEntry) bool {
	if a.FieldsV1 == nil || b.FieldsV1 == nil {
		return a.FieldsV1 == b.FieldsV1
	}
	return bytes.Equal(a.FieldsV1.GetRawBytes(), b.FieldsV1.GetRawBytes())
}

func timeOf(e *metav1.ManagedFieldsEntry) time.Time {
	if e.Time == nil {
		return time.Time{}
	}
	return e.Time.Time
}

func compare(a, b kinformers.Stream) int {
	return cmp.Or(
		cmp.Compare(a.Namespace, b.Namespace),
		cmp.Compare(a.Resource.Group, b.Resource.Group),
		cmp.Compare(a.Resource.Resource, b.Resource.Resource),
		cmp.Compare(a.Resource.Version, b.Resource.Version),
	)
}
