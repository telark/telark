package passkey

import (
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/response"
	passkeyutils "github.com/telark/telark/services/exporter/internal/utils/auth/passkey"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func GetPasskeyByCredentialID(w http.ResponseWriter, credentialID, userID string) {
	resource, err := passkeyutils.FindPasskeyByCredentialIDAndUserID(credentialID, userID)
	if err != nil {
		sharedutils.LogDebugAndSend(
			w,
			http.StatusNotFound,
			response.OperationNotFound,
			err.Error(),
			nil,
			err,
		)
		return
	}

	// The finder returns only a passkey whose spec is a map, the one thing the filter refuses.
	passkeyMap, _ := sharedutils.FilterData(resource)

	msg := fmt.Sprintf(string(messages.SuccessGetRes), resource.GetName(), resource.GetKind())
	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		msg,
		passkeyMap,
		nil,
	)
}
