package generics

import (
	"fmt"
	"net/http"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	globalerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/internal/kcore/crds/api"
	"github.com/telark/telark/services/exporter/internal/constants"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

func GenericGetCustomResource(w http.ResponseWriter, name string, md v1alpha1.Metadata) {
	result := api.GetCustomResourceByName(name, md)
	if status := sharedutils.StatusForResult(result); status != http.StatusOK {
		errorMsg := sharedutils.GenerateResourceError(globalerrors.ErrGetRes, name, result.Error)
		if status != http.StatusNotFound {
			response.LogAndSendResponse(w, status, response.OperationError, errorMsg, nil, result.Error)
			return
		}
		lg.Debug(fmt.Sprintf(string(constants.InfExternalDeletionResourceNotFound), name))
		sharedutils.LogDebugAndSend(
			w,
			http.StatusNotFound,
			response.OperationNotFound,
			errorMsg,
			nil,
			result.Error,
		)
		return
	}

	sendFilteredResourceResponse(w, result.Data, name, md.Kind)
}

// kcore's 200 carries the object, and the filter refuses any other value.
func sendFilteredResourceResponse(w http.ResponseWriter, data any, name, kind string) {
	filteredResource, err := sharedutils.FilterData(data)
	if err != nil {
		response.LogAndSendResponse(
			w,
			http.StatusInternalServerError,
			response.OperationUnprocessed,
			fmt.Sprintf(string(globalerrors.ErrFilterRes), err),
			nil,
			err,
		)
		return
	}

	msg := fmt.Sprintf(string(messages.SuccessGetRes), name, kind)
	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		msg,
		filteredResource,
		nil,
	)
}

func GenericListCustomResources(w http.ResponseWriter, resourceMetadata v1alpha1.Metadata) {
	GenericListCustomResourcesKeeping(w, resourceMetadata, nil)
}

// keep sees each raw item before filtering and may edit it; false drops it.
func GenericListCustomResourcesKeeping(w http.ResponseWriter, resourceMetadata v1alpha1.Metadata, keep func(*unstructured.Unstructured) bool) {
	result := api.ListCustomResources(resourceMetadata)

	if list, ok := result.Data.(*unstructured.UnstructuredList); ok && keep != nil {
		kept := list.Items[:constants.DefaultInitValue]
		for i := range list.Items {
			if keep(&list.Items[i]) {
				kept = append(kept, list.Items[i])
			}
		}
		list.Items = kept
	}

	filteredList, err := sharedutils.FilterData(result.Data)
	if err != nil {
		response.LogAndSendResponse(
			w,
			http.StatusInternalServerError,
			response.OperationUnprocessed,
			fmt.Sprintf(string(globalerrors.ErrFilterRes), err),
			nil,
			err,
		)
		return
	}

	sharedutils.LogByStatusAndSend(
		w,
		result.Status,
		response.OperationSuccess,
		string(messages.SuccessListRes),
		filteredList,
		result.Error,
	)
}
