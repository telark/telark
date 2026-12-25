package shared

import (
	"errors"
	"net/http"

	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/internal/kcore/crds/api"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func CheckResourceExists(resourceID string, md v1alpha1.Metadata, notFoundErr dataerrors.Error) error {
	exists, err := api.CheckCustomResourceExistsByName(resourceID, md)
	if err != nil {
		return err
	}
	if !exists {
		return errors.New(string(notFoundErr))
	}
	return nil
}

func ValidateResourceOrRespond(
	w http.ResponseWriter,
	resourceID string,
	md v1alpha1.Metadata,
	notFoundErr dataerrors.Error,
) bool {
	if err := CheckResourceExists(resourceID, md, notFoundErr); err != nil {
		statusCode := sharedutils.StatusForK8sError(err)
		if err.Error() == string(notFoundErr) {
			statusCode = http.StatusNotFound
		}
		response.LogAndSendResponse(
			w,
			statusCode,
			response.OperationError,
			err.Error(),
			nil,
			err,
		)
		return false
	}
	return true
}
