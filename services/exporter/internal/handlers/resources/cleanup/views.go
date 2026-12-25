package cleanup

import (
	"fmt"
	"net/http"

	globalerrors "github.com/telark/telark/internal/api/errors"
	metadata "github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/resources/finalizers"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/internal/kcore/crds/api"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func GetCleanupViewByID(w http.ResponseWriter, r *http.Request) {
	target, ok := resolveTargetFromRequest(w, r)
	if !ok {
		return
	}
	id, err := sharedutils.GetPathParam(w, r, constants.IDParam)
	if err != nil {
		return
	}
	result := api.GetCustomResourceByName(id, target.Metadata)
	if result.Status != http.StatusOK {
		response.LogAndSendResponse(w, sharedutils.StatusForResult(result), response.OperationError,
			result.Message, nil, result.Error)
		return
	}
	obj, ok := result.Data.(*unstructured.Unstructured)
	if !ok || obj == nil {
		response.LogAndSendResponse(w, http.StatusInternalServerError,
			response.OperationError, fmt.Sprintf(string(globalerrors.ErrGetRes), id, constants.ErrInvalidResourceTypeReturned), nil, nil)
		return
	}
	hidden, ok := hiddenUsers(w, r)
	if !ok {
		return
	}
	if hidden[obj.GetName()] && target.Metadata.Kind == metadata.UserMetadata.Kind {
		response.LogAndSendResponse(w, http.StatusNotFound, response.OperationNotFound, string(constants.ErrUserNotFound), nil, nil)
		return
	}
	view := projectCleanupView(obj, target.RefKeys, hidden)
	response.LogAndSendResponse(w, http.StatusOK, response.OperationSuccess,
		messageViewProjected, view, nil)
}

// The views name users by id and list group members; a restricted caller
// sees administrators in neither. nil means nothing to hide.
func hiddenUsers(w http.ResponseWriter, r *http.Request) (map[string]bool, bool) {
	if !authz.Restricted(r) {
		return nil, true
	}
	hidden, err := authz.HiddenUserIDs()
	if err != nil {
		response.LogAndSendResponse(w, http.StatusServiceUnavailable, response.OperationUnavailable,
			string(constants.ErrResourceLookupFailed), nil, err)
		return nil, false
	}
	return hidden, true
}

func ListCleanupViews(w http.ResponseWriter, r *http.Request) {
	target, ok := resolveTargetFromRequest(w, r)
	if !ok {
		return
	}
	result := api.ListCustomResources(target.Metadata)
	if result.Status != http.StatusOK {
		response.LogAndSendResponse(w, result.Status, response.OperationError,
			result.Message, nil, result.Error)
		return
	}
	list, ok := result.Data.(*unstructured.UnstructuredList)
	if !ok || list == nil {
		msg := fmt.Sprintf(string(globalerrors.ErrGetRes), target.Metadata.Plural, constants.ErrInvalidResourceTypeReturned)
		response.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, msg, nil, nil)
		return
	}
	hidden, ok := hiddenUsers(w, r)
	if !ok {
		return
	}
	views := make([]finalizers.CleanupView, constants.DefaultInitValue, len(list.Items))
	for i := range list.Items {
		if hidden[list.Items[i].GetName()] && target.Metadata.Kind == metadata.UserMetadata.Kind {
			continue
		}
		views = append(views, projectCleanupView(&list.Items[i], target.RefKeys, hidden))
	}
	response.LogAndSendResponse(w, http.StatusOK, response.OperationSuccess,
		messageViewsProjected, cleanupViewsResponse{Items: views}, nil)
}

type cleanupViewsResponse struct {
	Items []finalizers.CleanupView `json:"items"`
}
