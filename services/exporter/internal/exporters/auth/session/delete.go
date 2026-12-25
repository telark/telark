package session

import (
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	authmetadata "github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/internal/kcore/crds/api"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	"github.com/telark/telark/services/exporter/internal/utils/concurrency"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func DeleteSessionByToken(w http.ResponseWriter, token string) {
	resource, ok := sessionutils.FindSessionOrRespond(w, token)
	if !ok {
		return
	}

	sessionName := resource.GetName()

	lock := concurrency.GetLock(sessionName)
	lock.Lock()
	defer lock.Unlock()

	deleteResult := api.DeleteCustomResourceByName(sessionName, authmetadata.SessionMetadata)
	if deleteResult.Status != http.StatusOK {
		errorMsg := sharedutils.GenerateResourceError(errors.ErrDeleteRes, sessionName, deleteResult.Error)
		response.LogAndSendResponse(
			w,
			deleteResult.Status,
			response.OperationError,
			errorMsg,
			nil,
			deleteResult.Error,
		)
		return
	}

	msg := fmt.Sprintf(string(messages.SuccessDeleteRes), resource.GetName(), resource.GetKind())
	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		msg,
		nil,
		nil,
	)
}
