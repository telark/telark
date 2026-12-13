package role

import (
	"net/http"

	roledata "github.com/telark/telark/internal/data/resources/role"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/exporter/internal/constants"
	resourcesshared "github.com/telark/telark/services/exporter/internal/utils/resources/shared"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func GetExistingRoleForPatch(w http.ResponseWriter, roleID string) (*roledata.AccessRole, bool) {
	existingResource, ok := FindRoleByIDOrRespond(w, roleID)
	if !ok {
		return nil, false
	}

	sharedutils.ProjectDeletionTimestamp(existingResource)
	return resourcesshared.DecodeOrRespond(w, existingResource, ExtractRoleFromUnstructured)
}

func ExtractAndMergeRoleForPatch(existingRole *roledata.AccessRole, body map[string]any, w http.ResponseWriter) (*roledata.AccessRole, bool) {
	delete(body, constants.FieldPriority)
	delete(body, constants.FieldVersion)
	newRole, err := ExtractRoleSpecFromRequestBody(body)
	if err != nil {
		responseutils.SendResponse(
			w,
			http.StatusBadRequest,
			response.OperationError,
			err.Error(),
			nil,
		)
		return nil, false
	}
	if validateDenyRulesOrRespond(w, newRole.ScopesAndPermissions) != nil {
		return nil, false
	}

	mergedRole := MergeRoleAndPreparePatchBody(existingRole, newRole, body)
	delete(body, constants.FieldCreationDate)
	// The guards, the priority and the version follow the levels as the merge patch stores them:
	// the merge above keeps the scopes on [] and reads an omitted validity as permanent.
	written, err := patchedRoleLevels(existingRole, body)
	if err != nil {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, err.Error(), nil)
		return nil, false
	}
	mergedRole.ScopesAndPermissions, mergedRole.Status, mergedRole.Validity = written.ScopesAndPermissions, written.Status, written.Validity
	computePriorityAndVersion(existingRole, mergedRole, body)
	if mergedRole.Type != roledata.RoleTypeBuiltIn {
		if err := ValidatePriorityCapOrRespond(w, mergedRole.Priority); err != nil {
			return nil, false
		}
	}
	return mergedRole, true
}
