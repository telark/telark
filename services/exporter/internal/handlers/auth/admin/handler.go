package admin

import (
	stderrors "errors"
	"net/http"

	sessionclient "github.com/telark/telark/internal/api/clients/auth/session"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	sessionexp "github.com/telark/telark/services/exporter/internal/exporters/auth/session"
	"github.com/telark/telark/services/exporter/internal/startup"
	authutils "github.com/telark/telark/services/exporter/internal/utils/auth/shared"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

// The exporter checks the password itself, so auth alone can't mint an admin session.
func CreateAdminSession(optimizer *performance.Optimizer) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := sharedutils.GetSpec(w, r)
		if err != nil {
			return
		}
		req, err := sharedutils.ExtractStructFromBody[sessionclient.AdminSessionRequest](body)
		spec, isMap := body[constants.AdminSessionField].(map[string]any)
		if err != nil || !isMap {
			response.SendResponse(w, http.StatusBadRequest, response.OperationError, string(constants.ErrAdminSessionMissing), nil)
			return
		}
		if !verified(w, startup.VerifyAdminPassword(req.Password)) {
			return
		}
		release, ok := authz.GuardFence(w, r, constants.AdminUserName)
		if !ok {
			return
		}
		defer release()
		sessionexp.CreateSessionByUser(r.Context(), w, spec, constants.AdminUserName)
		authutils.InvalidateResourceCaches(optimizer, constants.ResourceUserSession, string(constants.OpCreate), constants.EmptyString)
	}
}

func ChangeAdminPassword(w http.ResponseWriter, r *http.Request) {
	body, err := sharedutils.GetSpec(w, r)
	if err != nil {
		return
	}
	req, err := sharedutils.ExtractStructFromBody[sessionclient.AdminPasswordChange](body)
	if err != nil {
		response.SendResponse(w, http.StatusBadRequest, response.OperationError, err.Error(), nil)
		return
	}
	if verified(w, startup.ChangeAdminPassword(req.CurrentPassword, req.NewPassword)) {
		response.SendResponse(w, http.StatusOK, response.OperationSuccess, constants.EmptyString, nil)
	}
}

// A wrong password and a refused new one are answers; anything else is a fault, and lets nothing through.
func verified(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return true
	case stderrors.Is(err, startup.ErrAdminPasswordWrong):
		response.SendResponse(w, http.StatusUnauthorized, response.OperationUnauthorized, err.Error(), nil)
	case stderrors.Is(err, startup.ErrAdminPasswordLength):
		response.SendResponse(w, http.StatusUnprocessableEntity, response.OperationUnprocessed, err.Error(), nil)
	default:
		response.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, err.Error(), nil, err)
	}
	return false
}
