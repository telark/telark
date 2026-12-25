package category

import (
	"errors"
	"net/http"

	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/exporter/internal/constants"
)

func handleCategoryError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrCategoryNotFound) {
		response.LogAndSendResponse(
			w,
			http.StatusNotFound,
			response.OperationNotFound,
			string(constants.ErrCategoryNotFound),
			nil,
			nil,
		)
		return
	}

	if errors.Is(err, ErrCategoriesCRDNotFound) {
		response.LogAndSendResponse(
			w,
			http.StatusNotFound,
			response.OperationNotFound,
			string(constants.ErrCategoriesCRDNotFound),
			nil,
			nil,
		)
		return
	}

	response.LogAndSendResponse(
		w,
		http.StatusInternalServerError,
		response.OperationError,
		err.Error(),
		nil,
		err,
	)
}
