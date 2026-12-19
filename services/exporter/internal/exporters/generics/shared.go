package generics

import (
	"fmt"
	"net/http"

	globalerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/response"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

// kcore's 200 carries the object, and the filter refuses any other value.
func filterAndRespond(w http.ResponseWriter, data any, name, kind string, messageType messages.Message) {
	filteredResource, ferr := sharedutils.FilterData(data)
	if ferr != nil {
		msg := fmt.Sprintf(string(globalerrors.ErrFilterRes), ferr)
		response.LogAndSendResponse(w, http.StatusBadRequest, response.OperationError, msg, nil, nil)
		return
	}

	msg := fmt.Sprintf(string(messageType), name, kind)
	response.LogAndSendResponse(w, http.StatusOK, response.OperationSuccess, msg, filteredResource, nil)
}
