package session

import (
	"net/http"

	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/constants"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	userutils "github.com/telark/telark/services/exporter/internal/utils/resources/user"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func ListSessionsByUser(w http.ResponseWriter, userID string) {
	if !userutils.ValidateUserOrRespond(w, userID) {
		return
	}

	sessions, err := sessionutils.FindSessionsByUserID(userID)
	if err != nil {
		response.LogAndSendResponse(
			w,
			http.StatusInternalServerError,
			response.OperationError,
			err.Error(),
			nil,
			err,
		)
		return
	}

	if len(sessions) == constants.DefaultInitValue {
		response.LogAndSendResponse(
			w,
			http.StatusOK,
			response.OperationSuccess,
			string(messages.SuccessListRes),
			map[string]any{constants.FieldItems: []any{}},
			nil,
		)
		return
	}

	filteredItems := make([]any, constants.DefaultInitValue, len(sessions))
	for i := range sessions {
		filtered, err := sharedutils.FilterData(&sessions[i])
		if err != nil {
			continue
		}
		// The view is a clone of the spec, so the proof leaves the listing and stays on the stored session.
		if view, ok := filtered.(*unstructured.Unstructured); ok {
			delete(view.Object, constants.FieldSessionProof)
		}
		filteredItems = append(filteredItems, filtered)
	}

	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		string(messages.SuccessListRes),
		map[string]any{constants.FieldItems: filteredItems},
		nil,
	)
}
