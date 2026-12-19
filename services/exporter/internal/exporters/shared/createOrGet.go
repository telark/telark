package shared

import (
	"context"
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/exporters/generics"
	"github.com/telark/telark/services/exporter/internal/utils/concurrency"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func CreateResource(ctx context.Context, w http.ResponseWriter, resourceMetadata v1alpha1.Metadata, name string, spec map[string]any) {
	lock := concurrency.GetLock(name)
	lock.Lock()
	defer lock.Unlock()
	generics.GenericCreateCustomResource(ctx, w, resourceMetadata, name, spec)
}

func GetOrListResource(w http.ResponseWriter, r *http.Request, resourceMetadata v1alpha1.Metadata, action string) {
	switch action {
	case constants.OpGet:
		handleGet(w, r, resourceMetadata)
	case constants.OpList:
		generics.GenericListCustomResources(w, resourceMetadata)
	default:
		handleInvalidAction(w, action)
	}
}

func handleGet(w http.ResponseWriter, r *http.Request, resourceMetadata v1alpha1.Metadata) {
	name, err := sharedutils.GetPathParam(w, r, constants.NameParam)
	if err != nil {
		msg := fmt.Sprintf(string(errors.ErrRestRequiredParam), constants.NameParam)
		sharedutils.LogAndReturnError(w, http.StatusBadRequest, msg, err)
		return
	}

	generics.GenericGetCustomResource(w, name, resourceMetadata)
}

func handleInvalidAction(w http.ResponseWriter, action string) {
	message := fmt.Sprintf("%s %s", string(errors.ErrInvalidAction), action)
	response.LogAndSendResponse(w, http.StatusBadRequest, response.OperationError, message, nil, nil)
}
