package response

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/logger"
)

type OperationStatus string

const (
	OperationSuccess       OperationStatus = "Success"
	OperationAlreadyExists OperationStatus = "Already Exists"
	OperationNotCreated    OperationStatus = "Not Created"
	OperationNotUpdated    OperationStatus = "Not Updated"
	OperationNotFound      OperationStatus = "Not Found"
	OperationDeleted       OperationStatus = "Deleted"
	OperationUnprocessed   OperationStatus = "Unprocessed"
	OperationUnauthorized  OperationStatus = "Unauthorized"
	OperationForbidden     OperationStatus = "Forbidden"
	OperationUnavailable   OperationStatus = "Unavailable"
	OperationError         OperationStatus = "Error"
)

type GenericResponse struct {
	Status    int    `json:"status"`
	Operation string `json:"operation,omitempty"`
	Message   string `json:"message,omitempty"`
	Data      any    `json:"data,omitempty"`
}

// A refusal's stable code sits beside its message, so clients branch on the code, not the wording.
type RefusalResponse struct {
	GenericResponse
	Code string `json:"code,omitempty"`
}

func NewGenericResponse(
	status int,
	operation OperationStatus,
	data any,
	message string,
) *GenericResponse {
	return &GenericResponse{
		Status:    status,
		Operation: string(operation),
		Data:      data,
		Message:   message,
	}
}

// Encoding happens before WriteHeader so a failure can still send its own 500.
func writeJSON(w http.ResponseWriter, status int, payload any) {
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(payload); err != nil {
		http.Error(
			w,
			fmt.Sprintf(string(errors.ErrRestEncodeResponse), err),
			http.StatusInternalServerError,
		)
		return
	}

	w.Header().Set("Content-Type", string(base.JSON))
	w.WriteHeader(status)
	if _, err := w.Write(body.Bytes()); err != nil {
		logger.NewCustomLogger(constants.LoggerPrefixRest).Warn(fmt.Sprintf(string(errors.ErrRestEncodeResponse), err))
	}
}

func SendSingleResponse(w http.ResponseWriter, response *GenericResponse) {
	writeJSON(w, response.Status, response)
}

func SendRefusalResponse(w http.ResponseWriter, response *RefusalResponse) {
	writeJSON(w, response.Status, response)
}
