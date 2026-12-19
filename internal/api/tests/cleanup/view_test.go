package cleanup

import (
	"testing"

	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/resources/finalizers"
)

const (
	cleanupFinalizer = "telark.io/cleanup"
	otherFinalizer   = "example.com/other"
	deletionStamp    = "2026-10-01T00:00:00Z"
)

// A record is released only while it is being deleted and still holds the finalizer, so a missing
// view or an empty deletion timestamp reads as neither.
func TestCleanupView(t *testing.T) {
	stamp, blank := deletionStamp, constants.EmptyString
	cases := []struct {
		name         string
		view         *finalizers.CleanupView
		deleting     bool
		hasFinalizer bool
	}{
		{"no view", nil, false, false},
		{"live, no finalizer", &finalizers.CleanupView{}, false, false},
		{"blank timestamp", &finalizers.CleanupView{DeletionTimestamp: &blank, Finalizers: []string{cleanupFinalizer}}, false, true},
		{"deleting, other finalizer", &finalizers.CleanupView{DeletionTimestamp: &stamp, Finalizers: []string{otherFinalizer}}, true, false},
		{"deleting, finalizer held", &finalizers.CleanupView{DeletionTimestamp: &stamp, Finalizers: []string{cleanupFinalizer}}, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.view.IsDeleting(); got != c.deleting {
				t.Errorf("IsDeleting = %v, want %v", got, c.deleting)
			}
			if got := c.view.HasFinalizer(cleanupFinalizer); got != c.hasFinalizer {
				t.Errorf("HasFinalizer = %v, want %v", got, c.hasFinalizer)
			}
		})
	}
}
