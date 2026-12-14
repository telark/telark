package passkey

import (
	"errors"
	"fmt"
	"net/http"

	authdata "github.com/telark/telark/internal/data/auth"
	userresource "github.com/telark/telark/internal/data/resources/user"
	restshared "github.com/telark/telark/internal/rest/clients/shared"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	requestutils "github.com/telark/telark/internal/rest/utils/request"
	"github.com/telark/telark/services/auth/internal/bootstrap"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
)

func GetPasskeys(w http.ResponseWriter, r *http.Request) {
	userID, err := authhelper.ValidateSessionFromRequest(r)
	if err != nil {
		shared.SendErrorResponse(w, http.StatusUnauthorized, err)
		return
	}

	passkeyClient := clients.GetPasskeyClient()
	passkeys, err := passkeyClient.GetAllPasskeysByUser(userID)
	if err != nil {
		shared.HandleError(w, errors.New(string(constants.ErrInternalServerError)),
			http.StatusInternalServerError,
			fmt.Sprintf(string(constants.ErrFailedProxyRequest), err))
		return
	}

	shared.SendJSONResponse(w, http.StatusOK, passkeys)
}

func CreatePasskey(w http.ResponseWriter, r *http.Request) {
	user, userID, enrollDigest, err := authhelper.GetUserForRegistration(r, webauthnhelper.RegistrationChallengeOwner)
	if err != nil {
		statusCode := http.StatusBadRequest
		if shared.IsError(err, constants.ErrUserAlreadyHasPasskeys) {
			statusCode = http.StatusUnauthorized
		}
		shared.SendErrorResponse(w, statusCode, err)
		return
	}

	deviceName, deviceType, err := authhelper.ValidateDeviceHeaders(r)
	if err != nil {
		shared.SendErrorResponse(w, http.StatusBadRequest, err)
		return
	}

	credential, generation, err := webauthnhelper.FinishRegistration(userID, user.Username, user.Fullname, enrollDigest, r)
	if err != nil {
		shared.SendErrorResponse(w, shared.GetStatusCodeForWebAuthnError(err, http.StatusUnauthorized), err)
		return
	}

	// Spent before any write, so a refused link (spent by another ceremony, revoked, expired) saves nothing.
	if err := authhelper.SpendEnrollToken(userID, enrollDigest); err != nil {
		shared.SendErrorResponse(w, registrationStatus(err), err)
		return
	}

	// A self-registration is saved only now that its credential verified.
	rollback := func() {
		// An existing user has nothing to undo.
	}
	if user.ID == constants.EmptyString {
		if user, err = authhelper.CreatePendingUser(user); err != nil {
			shared.SendErrorResponse(w, registrationStatus(err), err)
			return
		}
		userID = user.ID
		rollback = func() { authhelper.DiscardPendingUser(userID) }
	}

	passkey := authhelper.CreatePasskeyFromCredential(
		userID, credential, deviceName, deviceType, credential.Flags.BackupEligible, credential.Flags.BackupState)
	stamp := authdata.Stamp{Generation: generation, Link: enrollDigest}
	if heldForCoSign(w, passkey, stamp, rollback) {
		return
	}
	data, saved := saveCredential(w, user, passkey, stamp, rollback)
	if !saved {
		return
	}
	authhelper.CompleteInvite(user, enrollDigest != constants.EmptyString)

	shared.SendJSONResponse(w, http.StatusCreated, data)
}

// Once the pinned account has an anchor, the exporter takes a new passkey only with an anchored one's co-sign: auth
// holds the passkey and answers with the ceremony to run. Says whether it answered.
func heldForCoSign(w http.ResponseWriter, passkey *authdata.Passkey, stamp authdata.Stamp, rollback func()) bool {
	held, err := bootstrap.Hold(passkey, stamp)
	if err != nil {
		rollback()
		shared.SendErrorResponse(w, http.StatusServiceUnavailable, err)
		return true
	}
	if held {
		shared.SendJSONResponse(w, http.StatusAccepted,
			bootstrapeps.CoSignResult{CredentialID: passkey.CredentialID, Action: bootstrapeps.ActionAddPasskey})
	}
	return held
}

// The identity, then the passkey, each after a fresh look at the freeze and with the ceremony's stamp: the exporter writes neither for a registration
// begun before an auth request froze the account, except the one a recovery's link opened while the freeze holds that link.
func saveCredential(
	w http.ResponseWriter, user *userresource.User, passkey *authdata.Passkey, stamp authdata.Stamp, rollback func(),
) (any, bool) {
	if refuseFrozen(w, passkey.UserID, stamp.Link, rollback) {
		return nil, false
	}
	if err := authhelper.AttachPasskeyIdentity(passkey.UserID, user, passkey.CredentialID, stamp); err != nil {
		rollback()
		shared.HandleError(w, errors.New(string(constants.ErrInternalServerError)),
			http.StatusInternalServerError, err.Error())
		return nil, false
	}
	if refuseFrozen(w, passkey.UserID, stamp.Link, rollback) {
		return nil, false
	}
	data, err := authhelper.CreatePasskey(passkey.UserID, passkey, stamp)
	if err != nil {
		rollback()
		sendProxyError(w, err)
		return nil, false
	}
	return data, true
}

func refuseFrozen(w http.ResponseWriter, userID, enrollDigest string, rollback func()) bool {
	err := authhelper.RefuseFrozen(userID, enrollDigest)
	if err == nil {
		return false
	}
	rollback()
	shared.SendErrorResponse(w, shared.GetStatusCodeForWebAuthnError(err, http.StatusServiceUnavailable), err)
	return true
}

func GetSinglePasskey(w http.ResponseWriter, r *http.Request) {
	userID, credentialID, err := authhelper.ValidateSessionAndExtractCredentialID(r)
	if err != nil {
		shared.SendErrorResponse(w, shared.GetStatusCodeForAuthError(err), err)
		return
	}

	passkeyClient := clients.GetPasskeyClient()
	passkey, err := passkeyClient.GetPasskeyByUserAndCredentialID(userID, credentialID)
	// An unknown credential is the caller's answer; only an exporter that failed to answer is logged.
	if errors.Is(err, restshared.ErrNotFound) {
		shared.SendErrorResponse(w, http.StatusNotFound, errors.New(string(constants.ErrPasskeyNotFound)))
		return
	}
	if err != nil {
		shared.HandleError(w, errors.New(string(constants.ErrPasskeyNotFound)),
			http.StatusNotFound,
			fmt.Sprintf(string(constants.ErrFailedProxyRequest), err))
		return
	}

	shared.SendJSONResponse(w, http.StatusOK, passkey)
}

func UpdatePasskey(w http.ResponseWriter, r *http.Request) {
	userID, credentialID, err := authhelper.ValidateSessionAndExtractCredentialID(r)
	if err != nil {
		shared.SendErrorResponse(w, shared.GetStatusCodeForAuthError(err), err)
		return
	}

	var req UpdatePasskeyRequest
	if err := shared.DecodeRequestBody(r, &req); err != nil {
		shared.SendErrorResponse(w, http.StatusBadRequest, err)
		return
	}

	// Auth stamps lastUsedTimestamp itself at each sign-in; a client may not set it.
	if req.LastUsedTimestamp != nil {
		shared.SendErrorResponse(w, http.StatusBadRequest, errors.New(string(constants.ErrLastUsedServerSet)))
		return
	}
	updateData := make(map[string]any, constants.MaxUpdateFields)
	if req.DeviceName != nil {
		name, err := authhelper.CheckDeviceName(*req.DeviceName, constants.PasskeyFieldDeviceName)
		if err != nil {
			shared.SendErrorResponse(w, http.StatusBadRequest, err)
			return
		}
		updateData[constants.PasskeyFieldDeviceName] = name
	}

	data, err := authhelper.UpdatePasskey(userID, credentialID, updateData)
	if err != nil {
		sendProxyError(w, err)
		return
	}

	shared.SendJSONResponse(w, http.StatusOK, data)
}

func DeletePasskey(w http.ResponseWriter, r *http.Request) {
	var req DeletePasskeyRequest
	forceLastDelete := constants.DefaultForceLastDelete
	if err := shared.DecodeRequestBody(r, &req); err != nil {
		// The body is optional, but one over the cap is refused as on every other route.
		if errors.Is(err, requestutils.ErrRequestBodyTooLarge) {
			shared.SendErrorResponse(w, http.StatusRequestEntityTooLarge, err)
			return
		}
		lg.Debug(fmt.Sprintf(string(constants.ErrFailedDecodeRequest), err))
	} else {
		forceLastDelete = req.ForceLastDelete
	}

	// The caller is bound to its own session, never to a request header.
	userID, credentialID, err := authhelper.ValidateSessionAndExtractCredentialID(r)
	if err != nil {
		shared.SendErrorResponse(w, shared.GetStatusCodeForAuthError(err), err)
		return
	}

	if err := authhelper.DeletePasskey(userID, credentialID, forceLastDelete); err != nil {
		sendProxyError(w, err)
		return
	}

	shared.SendSuccessResponse(w, string(constants.SuccessPasskeyDeleted), nil)
}

// A 4xx is the exporter's verdict on this request and is relayed as is; a 5xx
// stays an opaque internal error.
func sendProxyError(w http.ResponseWriter, err error) {
	proxyErr, ok := errors.AsType[*authhelper.ProxyError](err)
	if ok && proxyErr.Status < http.StatusInternalServerError {
		shared.SendErrorResponse(w, proxyErr.Status, err)
		return
	}
	shared.HandleError(w, errors.New(string(constants.ErrInternalServerError)),
		http.StatusInternalServerError, fmt.Sprintf(string(constants.ErrFailedProxyRequest), err))
}
