package session

import (
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func GetSessionByToken(w http.ResponseWriter, token string) {
	resource, ok := sessionutils.FindSessionOrRespond(w, token)
	if !ok {
		return
	}

	session, err := sessionutils.ValidateSessionExpiration(resource)
	if err != nil {
		sharedutils.HandleValidationError(w, err)
		return
	}
	if !sessionutils.ServedInMode(session.UserID) {
		sharedutils.LogDebugAndSend(w, http.StatusNotFound, response.OperationNotFound, string(constants.ErrSessionNotFound), nil, authz.ErrNotFound)
		return
	}

	// Gone, like an expired one: every service reads that as the session's end, not as an outage.
	if err := bootstrap.ProveSession(resource.GetName(), session); err != nil {
		refuseUnproven(w, err, http.StatusGone)
		return
	}

	// The sign-in's assertion proves the session to the exporter alone, so no reader gets it.
	session.Proof = constants.EmptyString
	// A typed session always marshals to a JSON object and back.
	sessionMap, _ := sharedutils.StructToSpecMap(session)

	// The browser holds its session only in an HttpOnly cookie, so the name is how it knows which listed device is it.
	sessionMap[constants.MetadataField] = map[string]any{constants.FieldName: resource.GetName()}

	msg := fmt.Sprintf(string(messages.SuccessGetRes), resource.GetName(), resource.GetKind())
	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		msg,
		sessionMap,
		nil,
	)
}
