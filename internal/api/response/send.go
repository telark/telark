package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/logger"
)

func LogAndSendResponse(
	w http.ResponseWriter,
	status int,
	operation OperationStatus,
	message string,
	data any,
	err error,
) {
	logMessage(message, err)
	SendResponse(w, status, operation, message, data)
}

func SendResponse(
	w http.ResponseWriter,
	status int,
	operation OperationStatus,
	message string,
	data any,
) {
	SendSingleResponse(w, NewGenericResponse(status, operation, data, message))
}

func LogAndReturnResponse(
	status int,
	operation OperationStatus,
	message string,
	data any,
	err error,
) *GenericResponse {
	logMessage(message, err)
	return NewGenericResponse(status, operation, data, message)
}

func logMessage(message string, err error) {
	if err != nil {
		logger.NewCustomLogger(constants.LoggerPrefixRest).Error(WithCause(message, err))
	}
}

// Most messages are built around their cause, which then must not print twice.
func WithCause(message string, err error) string {
	if strings.Contains(message, err.Error()) {
		return message
	}
	return fmt.Sprintf("%s: %v", message, err)
}

// A refused call keeps the peer's own words; a 5xx body stays out (internal detail).
func FailedStatusMessage(result *base.HTTPResult) string {
	detail := constants.PeerServerErrorMessage
	if result.Status < http.StatusInternalServerError {
		detail = printable(result.Body)
	}
	return fmt.Sprintf(string(constants.HTTPStatus), result.Status, detail)
}

// The message can reach a log line, a response or a CR status: it stays short and holds no control character.
func printable(body []byte) string {
	if len(body) > constants.PeerErrorMessageLimit {
		body = body[:constants.PeerErrorMessageLimit]
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return constants.DropRune
		}
		return r
	}, strings.ToValidUTF8(string(body), constants.EmptyString))
}

func ReadAndParseGenericResponse(result *base.HTTPResult) *GenericResponse {
	body := result.Body
	if result.ReadErr != nil {
		return LogAndReturnResponse(
			http.StatusInternalServerError,
			OperationError,
			fmt.Sprintf(string(errors.ErrRestReadResponseBody), result.ReadErr),
			nil,
			result.ReadErr,
		)
	}

	// Only 200 OK and 202 Accepted are considered success. The peer's body stays
	// out of the log (it can carry PII).
	if result.Status != http.StatusOK && result.Status != http.StatusAccepted {
		return NewGenericResponse(result.Status, OperationError, nil, FailedStatusMessage(result))
	}

	if len(body) == constants.DefaultInitValue {
		return LogAndReturnResponse(
			result.Status,
			OperationSuccess,
			"Operation completed successfully",
			nil,
			nil,
		)
	}

	var genericResp GenericResponse
	err := json.Unmarshal(body, &genericResp)
	if err != nil {
		return LogAndReturnResponse(
			http.StatusUnprocessableEntity,
			OperationError,
			fmt.Sprintf(string(errors.ErrRestUnmarshalResponseToGeneric), err),
			nil,
			err,
		)
	}

	return &genericResp
}
