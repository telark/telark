package images

import (
	"context"
	"net/http"

	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/images"
)

func GetRepository(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get(constants.ImagesNameParam)
	if !images.ValidRepository(name) {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, string(constants.InfoImagesBadRepository), nil)
		return
	}
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesReadTimeout)
	defer cancel()
	data, err := svc.Repository(ctx, name)
	if err != nil {
		readFailed(w, r, err)
		return
	}
	if data == nil {
		responseutils.SendResponse(w, http.StatusNotFound, response.OperationError, string(constants.InfoImagesNoRepository), nil)
		return
	}
	send(w, r, data, constants.InfoImagesRepositoryRead)
}
