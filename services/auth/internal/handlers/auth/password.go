package auth

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"net/http"

	sessionclient "github.com/telark/telark/internal/api/clients/auth/session"
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	"github.com/telark/telark/services/auth/internal/helpers/auth"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
)

// Single-admin mode. The exporter checks the password and makes the session in one call; every refusal reads the
// same, so a guess learns nothing.
func LoginPassword(w http.ResponseWriter, r *http.Request) {
	var req sessionclient.AdminSessionRequest
	if !decodePasswordBody(w, r, &req) {
		return
	}
	user, err := auth.GetUserByIDWithErrorHandling(constants.AdminUserName)
	if err != nil {
		sendSessionError(w, err)
		return
	}
	session, expiresAt, err := auth.NewSession()
	if err != nil {
		sendSessionError(w, err)
		return
	}
	session.UserID = constants.AdminUserName
	req.Session = session
	if !relayed(w, clients.GetSessionClient().CreateAdminSession(&req), constants.ErrFailedCreateSession) {
		return
	}
	auth.SetSessionCookie(w, session.SessionToken, expiresAt)
	auth.Dispatch(func() { auth.UpdateUserLastLogin(constants.AdminUserName) })
	shared.SendJSONResponse(w, http.StatusOK, LoginFinishResponse{User: user})
}

func ChangeAdminPassword(w http.ResponseWriter, r *http.Request) {
	var change sessionclient.AdminPasswordChange
	if decodePasswordBody(w, r, &change) &&
		relayed(w, clients.GetSessionClient().ChangeAdminPassword(&change), constants.ErrAdminPasswordChange) {
		shared.SendSuccessResponse(w, string(constants.SuccessAdminPasswordChanged), nil)
	}
}

// The decode error never quotes the body, which holds a password.
func decodePasswordBody(w http.ResponseWriter, r *http.Request, into any) bool {
	body, err := shared.ReadRequestBody(r)
	if err == nil {
		err = json.Unmarshal(body, into)
	}
	if err != nil {
		shared.SendErrorResponse(w, http.StatusBadRequest, stderrors.New(string(constants.ErrPasswordBodyInvalid)))
		return false
	}
	return true
}

// A wrong password is the generic 401 and a refused new one keeps the exporter's 422; anything else is a fault.
func relayed(w http.ResponseWriter, resp *response.GenericResponse, fault errors.Error) bool {
	switch {
	case resp.Status == http.StatusUnauthorized:
		shared.SendErrorResponse(w, http.StatusUnauthorized, stderrors.New(string(constants.ErrPasswordLoginFailed)))
	case resp.Status == http.StatusUnprocessableEntity:
		shared.SendErrorResponse(w, http.StatusUnprocessableEntity, stderrors.New(shared.ExporterMessage(resp.Message)))
	case resp.Status >= constants.HTTPBadRequest:
		shared.HandleError(w, stderrors.New(string(constants.ErrInternalServerError)), http.StatusInternalServerError,
			fmt.Sprintf(string(fault), shared.ExporterMessage(resp.Message)))
	default:
		return true
	}
	return false
}
