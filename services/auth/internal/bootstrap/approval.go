package bootstrap

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	authdata "github.com/telark/telark/internal/api/auth"
	eps "github.com/telark/telark/internal/api/endpoints/bootstrap"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
	userresource "github.com/telark/telark/internal/api/resources/user"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
)

var (
	lg = logger.GetLogger(constants.LoggerPrefixHelper)
	// What the pinned account signs for with no sign-in: a decision on its newest request, or its new passkey.
	actions = []string{eps.ActionApprove, eps.ActionDeny, eps.ActionAddPasskey}

	ErrAction          = errors.New(string(constants.ErrBootstrapActionInvalid))
	ErrNotOpen         = errors.New(string(constants.ErrBootstrapRequestNotOpen))
	ErrNoPasskey       = errors.New(string(constants.ErrBootstrapNoPasskey))
	ErrApproveRecover  = waitError(constants.ErrBootstrapApproveRecover)
	ErrDenyRecovering  = errors.New(string(constants.ErrBootstrapDenyRecovering))
	ErrRecoveryPasskey = errors.New(string(constants.ErrRecoveryPasskey))
)

// The pinned account approves or denies the newest request, or co-signs the passkey held under id, with a
// user-verified passkey assertion and no sign-in.
func StartApproval(r *http.Request, id, action string) (*protocol.CredentialAssertion, error) {
	if !slices.Contains(actions, action) {
		return nil, ErrAction
	}
	status, err := pinnedStatus()
	if err == nil && action != eps.ActionAddPasskey {
		err = decidableNow(status, id, action)
	}
	if err != nil {
		return nil, err
	}
	binding, err := signedFor(status.UserID, id, action)
	if err != nil {
		return nil, err
	}
	user, _, err := pinnedUser(status)
	if err != nil {
		return nil, err
	}
	wa, err := webauthnhelper.GetWebAuthnFor(r)
	if err != nil {
		return nil, err
	}
	options, _, err := wa.BeginLogin(user, webauthn.WithChallenge(authdata.ChallengeFor(binding)),
		webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, fmt.Errorf(string(constants.ErrChallengeGenerationFailed), err)
	}
	if err := webauthnhelper.StoreChallengeAt(constants.RedisKeyPrefixBootstrapAssert+id, options.Response.Challenge.String()); err != nil {
		return nil, err
	}
	return options, nil
}

// No session is created and lastLoginAt isn't stamped: an approval isn't a sign-in. The exporter's answer is relayed.
func FinishApproval(r *http.Request, id string, bodyBytes []byte) (*response.GenericResponse, error) {
	var body eps.AssertionBody
	if err := json.Unmarshal(bodyBytes, &body); err != nil || !slices.Contains(actions, body.Action) {
		return nil, ErrAction
	}
	challenge, err := webauthnhelper.ConsumeChallengeAt(constants.RedisKeyPrefixBootstrapAssert+id, bodyBytes)
	if err != nil {
		return nil, err
	}
	// The authenticator signed this action for this request: another request's assertion, a replay, or a deny
	// challenge swapped in Redis for an approve one doesn't match. A co-sign is matched to the passkey it spends.
	if body.Action != eps.ActionAddPasskey && !authdata.Bound(challenge.Challenge, authdata.BindingOf(id, body.Action)) {
		return nil, errors.New(string(constants.ErrChallengeNotFound))
	}
	status, err := pinnedStatus()
	if err != nil {
		return nil, err
	}
	user, passkeys, err := pinnedUser(status)
	if err != nil {
		return nil, err
	}
	if _, err := webauthnhelper.VerifyCredential(challenge, user, user.Credentials, passkeys, r, protocol.VerificationRequired); err != nil {
		return nil, err
	}
	switch body.Action {
	case eps.ActionAddPasskey:
		return addHeld(status.UserID, id, challenge.Challenge, bodyBytes)
	case eps.ActionApprove:
		return clients.GetBootstrapClient().Approve(id, bodyBytes), nil
	}
	if err := refuseDenyWhileFrozen(status.UserID); err != nil {
		return nil, err
	}
	return clients.GetBootstrapClient().Cancel(id, telarkconfig.BootstrapReasonDenied), nil
}

// What the assertion signs for: a decision binds its request and its action, a co-sign the held passkey's id and key
// and when auth verified it.
func signedFor(userID, id, action string) ([sha256.Size]byte, error) {
	if action != eps.ActionAddPasskey {
		return authdata.BindingOf(id, action), nil
	}
	held, err := heldFor(userID, id, false)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return held.binding(), nil
}

// The newest request, open to this action: a recovery is never approved, and nothing is denied while an auth request holds
// the account frozen, so a run ends the way it began (its link's passkey would outlive a deny that landed mid-run).
func decidableNow(status *telarkconfig.BootstrapStatus, id, action string) error {
	newest := status.Newest()
	switch {
	case newest == nil || newest.ID != id || !decidable(newest, action):
		return ErrNotOpen
	case action == eps.ActionApprove && newest.Kind == telarkconfig.BootstrapKindRecover:
		return ErrApproveRecover
	case action == eps.ActionDeny:
		return refuseDenyWhileFrozen(status.UserID)
	}
	return nil
}

func refuseDenyWhileFrozen(userID string) error {
	err := authhelper.RefuseFrozen(userID, constants.EmptyString)
	if shared.IsError(err, constants.ErrAccountRecovering) {
		return ErrDenyRecovering
	}
	return err
}

// A deny also takes back an approval; a sign-in leaves one alone.
func decidable(request *telarkconfig.BootstrapRequest, action string) bool {
	return request.State == telarkconfig.BootstrapStatePending ||
		request.State == telarkconfig.BootstrapStateApproved && action == eps.ActionDeny
}

// A passkey a recovery's link saved after the wait's mark, while that recovery is still open, came from a run that
// stopped before it finished: it signs in nothing (the next run removes it), and its refusal cancels nothing.
func RefuseRecoveryPasskey(user *userresource.User, passkeys []*authdata.Passkey, credentialID []byte) error {
	if !user.Bootstrap {
		return nil
	}
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrBootstrapStatusFailed), err))
		return shared.ErrBackendUnavailable
	}
	request := status.Newest()
	if status.UserID != user.ID || request == nil || request.Kind != telarkconfig.BootstrapKindRecover || !request.Open() {
		return nil
	}
	opened, err := time.Parse(time.RFC3339, request.OpenedAt)
	if err != nil {
		return err
	}
	if savedSince(passkeys, credentialID, opened.Add(config.AuthRequestWait())) {
		return ErrRecoveryPasskey
	}
	return nil
}

func savedSince(passkeys []*authdata.Passkey, credentialID []byte, mark time.Time) bool {
	for _, passkey := range passkeys {
		if passkey == nil || passkey.CreationTimestamp == nil {
			continue
		}
		id, err := authhelper.DecodeBase64URLWithFallback(passkey.CredentialID)
		created, createdErr := time.Parse(time.RFC3339, *passkey.CreationTimestamp)
		if err == nil && createdErr == nil && bytes.Equal(id, credentialID) && !created.Before(mark) {
			return true
		}
	}
	return false
}

func pinnedStatus() (*telarkconfig.BootstrapStatus, error) {
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrBootstrapStatusFailed), err))
		return nil, shared.ErrBackendUnavailable
	}
	if !status.Pinned() {
		return nil, ErrNotOpen
	}
	return status, nil
}

func pinnedUser(status *telarkconfig.BootstrapStatus) (*webauthnhelper.User, []*authdata.Passkey, error) {
	passkeys, err := clients.GetPasskeyClient().GetAllPasskeysByUser(status.UserID)
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrFailedGetPasskeys), err))
		return nil, nil, shared.ErrBackendUnavailable
	}
	credentials := webauthnhelper.ConvertPasskeysToCredentials(passkeys)
	if len(credentials) == constants.InitialCapacity {
		return nil, nil, ErrNoPasskey
	}
	return webauthnhelper.CreateUser(status.UserID, status.Email, status.Email, credentials), passkeys, nil
}

// A sign-in cancels a pending request, so whoever opened the auth request can't wait out an owner who is around. A failed
// cancel never fails the sign-in: the exporter reads lastLoginAt before a request completes.
func CancelOnSignIn(userID string) {
	status, err := clients.GetBootstrapClient().Status()
	if err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnBootstrapSignInNoStatus), err))
		return
	}
	request := status.Newest()
	if status.UserID != userID || request == nil || request.State != telarkconfig.BootstrapStatePending {
		return
	}
	resp := clients.GetBootstrapClient().Cancel(request.ID, telarkconfig.BootstrapReasonSignedIn)
	// Approved meanwhile: a sign-in leaves an approval alone.
	if resp.Status != http.StatusOK && resp.Status != http.StatusConflict {
		lg.Warn(fmt.Sprintf(string(constants.WarnBootstrapSignInCancel), request.ID, resp.Status, resp.Message))
	}
}

// Read when printed, so the text names the configured wait while errors.Is still matches the value.
func (e waitError) Error() string {
	return fmt.Sprintf(string(e), int(config.AuthRequestWait()/time.Hour))
}
