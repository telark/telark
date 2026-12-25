package group

import (
	"net/http"

	metadata "github.com/telark/telark/internal/api/metadata/v1alpha1"
	groupdata "github.com/telark/telark/internal/api/resources/group"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/constants"
	resourcesshared "github.com/telark/telark/services/exporter/internal/utils/resources/shared"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func ValidateAndPrepareGroup(group *groupdata.Group, w http.ResponseWriter) error {
	if err := sharedutils.ValidateRequiredField(group.Name, string(constants.ErrGroupNameCannotBeEmpty)); err != nil {
		response.SendResponse(
			w,
			http.StatusBadRequest,
			response.OperationError,
			err.Error(),
			nil,
		)
		return err
	}

	groupID, err := resourcesshared.GenerateUniqueResourceID(
		metadata.GroupMetadata,
		constants.GroupIDConfig,
	)
	if err != nil {
		response.LogAndSendResponse(
			w,
			http.StatusInternalServerError,
			response.OperationError,
			err.Error(),
			nil,
			err,
		)
		return err
	}
	group.ID = groupID
	return nil
}
