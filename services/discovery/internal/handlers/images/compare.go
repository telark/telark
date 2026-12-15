package images

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"

	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
)

var usage atomic.Pointer[imageusage.Sampler]

func InitUsage(s *imageusage.Sampler) {
	usage.Store(s)
}

func CompareVersions(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	query := imageusage.Query{
		Repository: params.Get(constants.ImagesNameParam), A: params.Get(constants.UsageParamA), B: params.Get(constants.UsageParamB),
		Workload: params.Get(constants.UsageParamWorkload),
	}
	if !images.ValidRepository(query.Repository) {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, string(constants.InfoImagesBadRepository), nil)
		return
	}
	if !query.Valid() {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, string(constants.InfoImagesBadCompare), nil)
		return
	}
	svc := usage.Load()
	inventory := service.Load()
	if svc == nil || inventory == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesReadTimeout)
	defer cancel()
	data, err := svc.Compare(ctx, query)
	if errors.Is(err, imageusage.ErrNoPair) {
		responseutils.SendResponse(w, http.StatusNotFound, response.OperationError, string(constants.InfoImagesNoCompareWorkload), nil)
		return
	}
	if err != nil {
		readFailed(w, r, err)
		return
	}
	scans, err := inventory.CompareScans(ctx, query.Repository, query.A, query.B)
	if err != nil {
		readFailed(w, r, err)
		return
	}
	send(w, r, compared{CompareData: data, CompareScans: scans}, constants.InfoImagesCompared)
}
