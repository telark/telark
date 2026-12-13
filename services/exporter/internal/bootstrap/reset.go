package bootstrap

import (
	"errors"
	"fmt"
	"time"

	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/exporter/internal/authrequests"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
	userutils "github.com/telark/telark/services/exporter/internal/utils/resources/user"
)

var ErrNotReset = errors.New(string(constants.ErrBootstrapNotReset))

// The cluster owner's last resort, with no request and no wait. Only an AuthRequest the API server holds with spec.reset,
// which the admission policy admits from a holder of authrequests/reset alone, runs it: auth's word is not enough.
func Reset(optimizer *performance.Optimizer, name string) (*Wipe, error) {
	// Taken before the read, so a second call for the same request finds the first one's mark.
	unlock := lockRequests()
	defer unlock()
	asked, started, err := authRequest(name)
	if err != nil {
		return nil, err
	}
	if started || !asked.Reset || asked.ResetAt != constants.EmptyString {
		return nil, ErrNotReset
	}
	accountID, err := accountOf(userutils.NormalizeEmail(asked.Email))
	if err != nil {
		return nil, err
	}
	// Held to the end, like a recovery's last pass: no passkey, session or identity write is in flight across the
	// deletes, and the new generation refuses every stamp from before it.
	fence.Lock()
	defer fence.Unlock()
	pinned, err := Status()
	switch {
	case err != nil:
		return nil, err
	case !pinned.Pinned():
		return nil, ErrNotPinned
	case accountID != pinned.UserID:
		return nil, ErrNotReset
	}
	// Marked before the first delete: auth reports the phase, so a compromised auth could replay an unmarked request.
	if err := authrequests.MarkReset(asked.ID, time.Now()); err != nil {
		return nil, err
	}
	if err := dropWaysIn(optimizer, accountID, constants.EmptyString); err != nil {
		return nil, err
	}
	// The anchor empties only once the passkeys are gone, so nothing seeds it again from them.
	status, err := update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		status.Passkeys = nil
		status.Generation++
		endFreeze(status, time.Now().UTC())
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	lg.Info(fmt.Sprintf(string(constants.InfBootstrapReset), accountID, asked.ID, asked.RequestedBy, status.Generation))
	return &Wipe{Pinned: accountID, RequestedBy: asked.RequestedBy}, nil
}
