package passkey

import (
	"net/http"

	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
)

var lg = logger.GetLogger(constants.LoggerPrefixHandler)

func registrationStatus(err error) int {
	switch {
	case shared.IsError(err, constants.ErrUserNotFound):
		return http.StatusNotFound
	case shared.IsError(err, constants.ErrRegistrationNeedsProof),
		shared.IsError(err, constants.ErrEnrollTokenInvalid):
		return http.StatusUnauthorized
	case shared.IsError(err, constants.ErrRegisterEmailMismatch),
		shared.IsError(err, constants.ErrReservedEmail),
		shared.IsError(err, constants.ErrSelfRegistrationDisabled):
		return http.StatusForbidden
	case shared.IsError(err, constants.ErrRedisEntryUnsigned):
		return http.StatusInternalServerError
	default:
		return http.StatusBadRequest
	}
}

func RegisterStart(w http.ResponseWriter, r *http.Request) {
	user, userID, enrollDigest, err := authhelper.GetUserForRegistrationStart(r)
	if err != nil {
		shared.SendErrorResponse(w, registrationStatus(err), err)
		return
	}

	options, challenge, err := webauthnhelper.StartRegistration(userID, user.Username, user.Fullname, enrollDigest, nil, r)
	if err != nil {
		shared.HandleError(w, err, shared.GetStatusCodeForWebAuthnError(err, http.StatusInternalServerError), err.Error())
		return
	}

	if enrollDigest != constants.EmptyString {
		if err := webauthnhelper.StoreEnrolledCeremony(challenge, enrollDigest); err != nil {
			shared.HandleError(w, err, http.StatusInternalServerError, err.Error())
			return
		}
	}

	shared.SendJSONResponse(w, http.StatusOK, RegisterStartResponse{Options: options})
}
