package session

import (
	"context"
	"errors"
	"net/http"

	authmetadata "github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/exporters/generics"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	"github.com/telark/telark/services/exporter/internal/utils/concurrency"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func CreateSessionByUser(ctx context.Context, w http.ResponseWriter, body map[string]any, userID string) {
	go sessionutils.PurgeExpiredSessionsForUser(userID)

	session, sessionName, err := sessionutils.ExtractSessionSpec(body, userID)
	if err != nil {
		responseutils.LogAndSendResponse(
			w,
			http.StatusBadRequest,
			response.OperationError,
			err.Error(),
			nil,
			nil,
		)
		return
	}

	if err := bootstrap.OpenSession(sessionName, session); err != nil {
		refuseUnproven(w, err, http.StatusForbidden)
		return
	}

	spec, err := sharedutils.StructToSpecMap(session)
	if err != nil {
		responseutils.LogAndSendResponse(
			w,
			http.StatusInternalServerError,
			response.OperationError,
			err.Error(),
			nil,
			nil,
		)
		return
	}

	lock := concurrency.GetLock(sessionName)
	lock.Lock()
	defer lock.Unlock()

	generics.GenericCreateCustomResource(ctx, w, authmetadata.SessionMetadata, sessionName, spec)
}

// A session of the pinned account without its proof is an answer, with the status its route gives it; a bootstrap
// status that can't be read is a fault, and lets no session through either.
func refuseUnproven(w http.ResponseWriter, err error, status int) {
	if errors.Is(err, bootstrap.ErrSessionProof) {
		responseutils.SendResponse(w, status, response.OperationError, err.Error(), nil)
		return
	}
	responseutils.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, err.Error(), nil, err)
}
