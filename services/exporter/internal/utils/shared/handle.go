package shared

import (
	"net/http"

	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/constants"
)

func HandleValidationError(w http.ResponseWriter, err error) {
	statusCode := http.StatusBadRequest
	errStr := err.Error()
	if errStr == string(constants.ErrChallengeExpired) || errStr == string(constants.ErrSessionExpired) {
		statusCode = http.StatusGone
	}
	if errStr == string(constants.ErrPasskeyNotFound) {
		statusCode = http.StatusNotFound
	}
	response.LogAndSendResponse(
		w,
		statusCode,
		response.OperationError,
		errStr,
		nil,
		nil,
	)
}
