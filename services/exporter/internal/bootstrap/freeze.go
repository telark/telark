package bootstrap

import (
	"errors"
	"fmt"
	"sync"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
)

var (
	ErrFrozen        = errors.New(string(constants.ErrBootstrapFrozen))
	ErrStale         = errors.New(string(constants.ErrBootstrapStale))
	ErrFreezeLost    = errors.New(string(constants.ErrBootstrapFreezeLost))
	ErrFreezeRequest = errors.New(string(constants.ErrBootstrapFreezeRequest))
	ErrFreezeWindow  = errors.New(string(constants.ErrBootstrapFreezeWindow))
	ErrUnsigned      = errors.New(string(constants.ErrBootstrapUnsigned))

	// A freeze and a recovery's last pass write-lock it, and each fenced write read-locks it from its check to its end
	// (one replica): once a freeze returns, none is in flight, and every stamp from before it is refused for good.
	fence sync.RWMutex
)

// Freezes the pinned account for the run of requestID and raises the generation in the same write. It replaces a
// freeze still in force: auth runs one request at a time.
func Freeze(requestID string) (*eps.FreezeResult, error) {
	if requestID == constants.EmptyString {
		return nil, ErrFreezeRequest
	}
	fence.Lock()
	defer fence.Unlock()
	status, err := update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		if !status.Pinned() {
			return false, ErrNotPinned
		}
		at := time.Now().UTC()
		status.Generation++
		status.Freeze = &telarkconfig.BootstrapFreeze{
			RequestID: requestID, StartedAt: stamp(at), ExpiresAt: stamp(at.Add(constants.BootstrapFreezeTTL)),
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	lg.Info(fmt.Sprintf(string(constants.InfBootstrapFrozen), requestID, status.Generation))
	return &eps.FreezeResult{Generation: status.Generation}, nil
}

// Keeps the freeze generation names for another BootstrapFreezeTTL. One that lapsed, or that a later freeze replaced,
// is lost: its run can't promise what it revoked.
func Extend(generation int64) (*eps.FreezeResult, error) {
	return prolong(generation, constants.EmptyString, constants.BootstrapFreezeTTL)
}

// While a recovery waits for its link, the freeze names that link's digest for the link's window, and only the
// registration the link opened passes it. A window that isn't positive would end the freeze instead, so it is refused.
func ForLink(generation int64, linkDigest string, window time.Duration) (*eps.FreezeResult, error) {
	if window <= constants.DefaultInitValue {
		return nil, ErrFreezeWindow
	}
	return prolong(generation, linkDigest, min(window, constants.BootstrapFreezeMaxWindow))
}

func prolong(generation int64, linkDigest string, ttl time.Duration) (*eps.FreezeResult, error) {
	status, err := update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		at := time.Now().UTC()
		if status.Generation != generation || !status.Frozen(at) {
			return false, ErrFreezeLost
		}
		if linkDigest != constants.EmptyString {
			status.Freeze.LinkDigest = linkDigest
		}
		status.Freeze.ExpiresAt = stamp(at.Add(ttl))
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	return &eps.FreezeResult{Generation: status.Generation}, nil
}

// Ends the freeze generation names. Any other is left alone and answers the same: a run that lost its turn must not
// thaw the next run's freeze, and a completed recovery already ended its own.
func Thaw(generation int64) (*eps.FreezeResult, error) {
	thawed := false
	status, err := update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		thawed = status.Generation == generation && endFreeze(status, time.Now().UTC())
		return thawed, nil
	})
	if err != nil {
		return nil, err
	}
	if thawed {
		lg.Info(fmt.Sprintf(string(constants.InfBootstrapThawed), generation))
	}
	return &eps.FreezeResult{Generation: status.Generation}, nil
}

// Says whether a freeze was in force.
func endFreeze(status *telarkconfig.BootstrapStatus, at time.Time) bool {
	frozen := status.Frozen(at)
	if frozen {
		status.Freeze.ExpiresAt = stamp(at)
	}
	return frozen
}

// The caller releases an admitted passkey, session or identity write once it ended. Only the pinned account is fenced,
// and a status that can't be read admits nothing.
func Admit(userID string, stamped authdata.Stamp) (release func(), err error) {
	fence.RLock()
	if err := refusal(userID, stamped); err != nil {
		fence.RUnlock()
		return nil, err
	}
	return fence.RUnlock, nil
}

// A passkey create that no anchored passkey signed for: admitted like any fenced write, and once the pinned account has
// an anchor, only as the registration a recovery's link opened. Every other passkey joins through AddPasskey.
func AdmitUnsigned(userID string, stamped authdata.Stamp, backupEligible bool) (release func(), err error) {
	release, err = Admit(userID, stamped)
	if err != nil {
		return nil, err
	}
	if err := unsigned(userID, stamped.Link, backupEligible); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func unsigned(userID, link string, backupEligible bool) error {
	status, err := Status()
	if err != nil {
		return err
	}
	if synced(backupEligible) {
		if err := refuseSynced(status, userID); err != nil {
			return err
		}
	}
	if status.Pinned() && status.UserID == userID && len(status.Passkeys) > constants.DefaultInitValue &&
		!status.FrozenFor(time.Now().UTC(), link) {
		return ErrUnsigned
	}
	return nil
}

// What the pinned account stores unsigned gets anchored (its first passkey, a recovery's), and before any pin a marked
// account's first passkey pins it: with deviceBoundOnly neither stores one that can be synced.
func refuseSynced(status *telarkconfig.BootstrapStatus, userID string) error {
	bootstrap := status.Pinned() && status.UserID == userID
	if !status.Pinned() {
		user, err := loadUser(userID)
		if err != nil {
			return err
		}
		bootstrap = user != nil && user.Bootstrap
	}
	if bootstrap {
		return ErrDeviceBound
	}
	return nil
}

func refusal(userID string, stamped authdata.Stamp) error {
	status, err := Status()
	if err != nil {
		return err
	}
	if !status.Pinned() || status.UserID != userID {
		return nil
	}
	at := time.Now().UTC()
	switch {
	case stamped.Generation == constants.EmptyString:
		return refuseUnstamped(status, at)
	case stamped.Generation != status.Stamp():
		return ErrStale
	case status.Frozen(at) && !status.FrozenFor(at, stamped.Link):
		return ErrFrozen
	}
	return nil
}

// An auth replica from before the stamp (a rolling upgrade) knows of no freeze, so its write may have begun during
// one: refused until BootstrapUnstampedGrace after the freeze ended. An end that doesn't parse never passes.
func refuseUnstamped(status *telarkconfig.BootstrapStatus, at time.Time) error {
	if status.Freeze == nil {
		return nil
	}
	ended, err := time.Parse(time.RFC3339, status.Freeze.ExpiresAt)
	if err != nil || at.Before(ended.Add(constants.BootstrapUnstampedGrace)) {
		return ErrFrozen
	}
	return nil
}
