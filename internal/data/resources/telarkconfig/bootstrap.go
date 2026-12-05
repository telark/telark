package telarkconfig

import (
	"strconv"
	"time"

	"github.com/telark/telark/internal/data/constants"
)

func (s *BootstrapStatus) Pinned() bool {
	return s != nil && s.PinnedAt != constants.EmptyString
}

// Requests are kept newest first, and only the newest can be open.
func (s *BootstrapStatus) Newest() *BootstrapRequest {
	if s == nil || len(s.Requests) == constants.DefaultInitValue {
		return nil
	}
	return &s.Requests[constants.DefaultInitValue]
}

func (r *BootstrapRequest) Open() bool {
	return r.State == BootstrapStatePending || r.State == BootstrapStateApproved
}

// The generation as auth stamps a write with it and the exporter compares it.
func (s *BootstrapStatus) Stamp() string {
	return strconv.FormatInt(s.Generation, generationBase)
}

// A freeze whose end doesn't parse holds: the exporter wrote it, so an unreadable one is not a reason to let writes in.
func (s *BootstrapStatus) Frozen(at time.Time) bool {
	if s == nil || s.Freeze == nil {
		return false
	}
	expires, err := time.Parse(time.RFC3339, s.Freeze.ExpiresAt)
	return err != nil || at.Before(expires)
}

// Whether the freeze in force lets through the registration the link with this digest opened.
func (s *BootstrapStatus) FrozenFor(at time.Time, linkDigest string) bool {
	return s.Frozen(at) && linkDigest != constants.EmptyString && s.Freeze.LinkDigest == linkDigest
}
