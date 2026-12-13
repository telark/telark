package generics

import (
	"fmt"
	"net/http"

	globalerrors "github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

// kcore's 200 carries the object, and the filter refuses any other value.
func filterAndRespond(w http.ResponseWriter, data any, name, kind string, messageType messages.Message) {
	filteredResource, ferr := sharedutils.FilterData(data)
	if ferr != nil {
		msg := fmt.Sprintf(string(globalerrors.ErrFilterRes), ferr)
		responseutils.LogAndSendResponse(w, http.StatusBadRequest, response.OperationError, msg, nil, nil)
		return
	}

	msg := fmt.Sprintf(string(messageType), name, kind)
	responseutils.LogAndSendResponse(w, http.StatusOK, response.OperationSuccess, msg, filteredResource, nil)
}
