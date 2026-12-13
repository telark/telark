package images

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync/atomic"

	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/rest/response"
	"github.com/telark/telark/internal/rest/utils/request"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/images"
)

var service atomic.Pointer[images.Collector]

func InitService(c *images.Collector) {
	service.Store(c)
}

func ListImages(w http.ResponseWriter, r *http.Request) {
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesReadTimeout)
	defer cancel()
	data, err := svc.List(ctx)
	if err != nil {
		readFailed(w, r, err)
		return
	}
	send(w, r, data, constants.InfoImagesListed)
}

// The ETag is the hash of the answer the reader gets, so it follows the excluded namespaces too.
func send(w http.ResponseWriter, r *http.Request, data any, message messages.Message) {
	etag := images.ETag(data)
	w.Header().Set(constants.HeaderETag, etag)
	if request.MatchesIfNoneMatch(r.Header.Get(constants.HeaderIfNoneMatch), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	responseutils.LogAndSendResponse(w, http.StatusOK, response.OperationSuccess, string(message), data, nil)
}

// Fails closed: without the excluded namespaces or Valkey the answer is a 503, never a partial inventory.
func readFailed(w http.ResponseWriter, r *http.Request, err error) {
	constants.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(
		fmt.Sprintf(string(constants.WarnImagesReadFailed), r.URL.RequestURI(), err))
	unavailable(w)
}

func unavailable(w http.ResponseWriter) {
	w.Header().Set(constants.HeaderRetryAfter, strconv.Itoa(constants.ImagesRetryAfterSec))
	responseutils.SendResponse(w, http.StatusServiceUnavailable, response.OperationError,
		string(constants.InfoImagesUnavailable), nil)
}
