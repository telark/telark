package authrequest

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/authrequest"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
)

// Link first, wipe after: the account keeps its passkeys until one registers with the link this run seals, and while
// the run waits for that, up to the link's window, the freeze lets only that registration through.
func (r *run) recoverAccount(ctx context.Context, userID string) {
	r.report(authrequest.Status{
		Phase:  authrequest.PhaseRecovering,
		Reason: fmt.Sprintf(constants.AuthRequestRecovering, r.email),
	})
	if !r.revokeWaysIn(userID) {
		return
	}
	issuedAt := time.Now()
	token, expiresAt, ok := r.issueLink(userID)
	if !ok || !r.extendRun() ||
		!r.step(func() error { return authhelper.FreezeForLink(r.frozen, token, constants.RecoveryLinkWindow) }) {
		return
	}
	r.linkReady(token, expiresAt)
	keep, ended, ok := r.await(ctx, userID, token, issuedAt)
	switch {
	case !ok:
	case keep == nil:
		r.expire(ctx, userID, issuedAt, ended)
	default:
		r.finishRecovery(userID, keep)
	}
}

// Once the freeze returns, the exporter has no write of the account in flight and refuses every one stamped before it,
// so the run waits for nothing. A failure before anything was revoked thaws at once; a later one lets the freeze lapse.
func (r *run) revokeWaysIn(userID string) bool {
	if !r.freeze() {
		return false
	}
	if !r.dropLinks(userID) || !r.refreeze() {
		r.thaw()
		return false
	}
	_, status := r.complete(bootstrapeps.CompleteBody{Revoke: true})
	if refused(status) {
		r.thaw()
	}
	return status == http.StatusOK
}

// Until a passkey registered since the link shows, the link's freeze lapses with its window, or the request ends (a
// sign-in begun before the freeze cancels it late). A lost run lock or an exporter that can't answer stops the run.
func (r *run) await(ctx context.Context, userID, token string, issuedAt time.Time) (keep *authdata.Passkey, ended, ok bool) {
	for {
		held := false
		if !pause(ctx, constants.RecoveryPollInterval) || !r.extendRun() || !r.step(func() (err error) {
			held, err = authhelper.FrozenForLink(userID, token)
			return err
		}) {
			return nil, false, false
		}
		// A lookup that failed is tried again at the next round.
		keep, _ = registered(userID, issuedAt)
		if ended = !r.stillOpen(); keep != nil || !held || ended {
			return keep, ended, true
		}
	}
}

// While the run waits, the freeze lets only the link's registration through, so a passkey created since the link was
// issued is the one it registered.
func registered(userID string, issuedAt time.Time) (*authdata.Passkey, error) {
	passkeys, err := clients.GetPasskeyClient().GetAllPasskeysByUser(userID)
	if err != nil {
		return nil, err
	}
	since := issuedAt.Truncate(time.Second)
	for _, passkey := range passkeys {
		if passkey == nil || passkey.CreationTimestamp == nil {
			continue
		}
		if created, err := time.Parse(time.RFC3339, *passkey.CreationTimestamp); err == nil && !created.Before(since) {
			return passkey, nil
		}
	}
	return nil, nil
}

// A failed read counts as open: the next round reads it again.
func (r *run) stillOpen() bool {
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		return true
	}
	newest := status.Newest()
	return newest != nil && newest.ID == r.requestID && newest.Open()
}

// The exporter keeps the link's passkey, removes every other passkey, session and passkey sign-in, and completes the
// request in the write that ends the freeze. A refusal thaws: the request ended meanwhile, and that passkey went too.
func (r *run) finishRecovery(userID string, keep *authdata.Passkey) {
	if !r.freeze() || !r.dropLinks(userID) || !r.refreeze() {
		return
	}
	_, status := r.complete(bootstrapeps.CompleteBody{Keep: keep.CredentialID})
	if status == http.StatusOK {
		r.end(authrequest.PhaseCompleted, fmt.Sprintf(constants.AuthRequestRecovered, r.requestID, r.email))
		return
	}
	if refused(status) {
		r.thaw()
	}
}

// The window or the request ended with no registration seen: the new freeze leaves no write of the link's in flight,
// so a last look hands a registration that landed late to the exporter; else the account keeps its passkeys.
func (r *run) expire(ctx context.Context, userID string, issuedAt time.Time, ended bool) {
	if !r.freeze() || !r.dropLinks(userID) {
		return
	}
	keep, err := r.lastLook(ctx, userID, issuedAt)
	if keep != nil {
		r.finishRecovery(userID, keep)
		return
	}
	if !r.thaw() {
		return
	}
	switch {
	case err != nil:
		r.failf(string(constants.ErrAuthRequestRunFailed), err)
	case ended:
		r.end(authrequest.PhaseCanceled, fmt.Sprintf(constants.AuthRequestEnded, r.requestID, r.email))
	default:
		r.end(authrequest.PhaseExpired, fmt.Sprintf(constants.AuthRequestLinkExpired, r.requestID))
	}
}

// The exporter purged the request's passkeys before this registration landed, so a failed read is retried under a
// renewed freeze rather than leaving the passkey on a closed request.
func (r *run) lastLook(ctx context.Context, userID string, issuedAt time.Time) (*authdata.Passkey, error) {
	keep, err := registered(userID, issuedAt)
	for attempt := constants.DefaultIncrementValue; err != nil && attempt < constants.RecoveryLastLookAttempts; attempt++ {
		if !pause(ctx, constants.RecoveryPollInterval) || !r.extendRun() || !r.refreeze() {
			return nil, err
		}
		keep, err = registered(userID, issuedAt)
	}
	return keep, err
}

// A refusal (4xx) is the exporter's finished answer: it changed nothing.
func refused(status int) bool {
	return status >= http.StatusBadRequest && status < http.StatusInternalServerError
}

func (r *run) extendRun() bool {
	return r.step(func() error { return authhelper.ExtendRun(r.lock) })
}

// A freeze only while the run still holds its lock: once that lapsed, the next run freezes the account itself. Each
// freeze is a new one, named by the generation the later calls carry.
func (r *run) freeze() bool {
	return r.extendRun() && r.step(func() (err error) {
		r.frozen, err = authhelper.Freeze(r.requestID)
		return err
	})
}

func (r *run) refreeze() bool {
	return r.step(func() error { return authhelper.Refreeze(r.frozen) })
}

func (r *run) thaw() bool {
	return r.step(func() error { return authhelper.Unfreeze(r.frozen) })
}

// The account's links and its open ceremonies.
func (r *run) dropLinks(userID string) bool {
	return r.step(func() error {
		return errors.Join(authhelper.DropLinks(userID), webauthnhelper.DropCeremonies(userID))
	})
}

func (r *run) step(op func() error) bool {
	err := op()
	if err != nil {
		r.failf(string(constants.ErrAuthRequestRunFailed), err)
	}
	return err == nil
}
