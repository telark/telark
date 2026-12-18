package images

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/rest/base"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/images"
)

func GetRegistryAccess(w http.ResponseWriter, r *http.Request) {
	sendRegistry(w, r, (*images.Collector).RegistryAccess, constants.InfoRegistryAccessRead)
}

func GetRegistryWork(w http.ResponseWriter, r *http.Request) {
	sendRegistry(w, r, (*images.Collector).RegistryWork, constants.InfoRegistryWork)
}

func GetRegistryPulls(w http.ResponseWriter, r *http.Request) {
	asked := r.URL.Query()[imagedata.RepositoryParam]
	sendRegistry(w, r, func(c *images.Collector, ctx context.Context) (*imagedata.ScanPulls, error) {
		return c.Pullable(ctx, asked)
	}, constants.InfoRegistryPulls)
}

func sendRegistry[T any](
	w http.ResponseWriter, r *http.Request, read func(*images.Collector, context.Context) (T, error), message messages.Message,
) {
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesReadTimeout)
	defer cancel()
	data, err := read(svc, ctx)
	if err != nil {
		readFailed(w, r, err)
		return
	}
	responseutils.SendResponse(w, http.StatusOK, response.OperationSuccess, string(message), data)
}

func PostRegistryResults(w http.ResponseWriter, r *http.Request) {
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesReadTimeout)
	defer cancel()
	issued, err := svc.IssuedRegistryWork(ctx)
	if err != nil {
		readFailed(w, r, err)
		return
	}
	var report imagedata.RegistryReport
	err = json.NewDecoder(http.MaxBytesReader(w, r.Body, base.MaxRequestBodySize)).Decode(&report)
	if err == nil {
		err = images.CheckRegistryReport(&report, issued)
	}
	if err != nil {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError,
			fmt.Sprintf(string(constants.InfoRegistryBadReport), err), nil)
		return
	}
	if err := svc.StoreRegistryReport(ctx, &report); err != nil {
		readFailed(w, r, err)
		return
	}
	responseutils.SendResponse(w, http.StatusOK, response.OperationSuccess, string(constants.InfoRegistryReported), nil)
}

func GetApplication(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get(constants.ImagesNameParam)
	if name == constants.EmptyString || len(name) > constants.ImagesApplicationMax {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, string(constants.InfoImagesBadApplication), nil)
		return
	}
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesReadTimeout)
	defer cancel()
	data, err := svc.Application(ctx, name)
	if err != nil {
		readFailed(w, r, err)
		return
	}
	if data == nil {
		responseutils.SendResponse(w, http.StatusNotFound, response.OperationError, string(constants.InfoImagesNoApplication), nil)
		return
	}
	send(w, r, data, constants.InfoImagesApplicationRead)
}
