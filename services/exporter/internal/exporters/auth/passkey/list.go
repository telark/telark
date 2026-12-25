package passkey

import (
	"net/http"

	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/constants"
	passkeyutils "github.com/telark/telark/services/exporter/internal/utils/auth/passkey"
	userutils "github.com/telark/telark/services/exporter/internal/utils/resources/user"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func ListPasskeysByUser(w http.ResponseWriter, userID string) {
	if !userutils.ValidateUserOrRespond(w, userID) {
		return
	}

	passkeys, err := passkeyutils.FindPasskeysByUserID(userID)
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

	if len(passkeys) == constants.DefaultInitValue {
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

	filteredItems := make([]any, constants.DefaultInitValue, len(passkeys))
	for i := range passkeys {
		filtered, err := sharedutils.FilterData(&passkeys[i])
		if err != nil {
			continue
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
