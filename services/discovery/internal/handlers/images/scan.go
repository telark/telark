package images

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/rest/base"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/images"
)

var (
	severities = []string{
		constants.EmptyString, imagedata.SeverityCritical, imagedata.SeverityHigh, imagedata.SeverityMedium, imagedata.SeverityLow,
		imagedata.SeverityUnknown,
	}
	scanRefusals = map[error]int{
		images.ErrScannerOff:      http.StatusServiceUnavailable,
		images.ErrNoScanVersion:   http.StatusNotFound,
		images.ErrNotScanned:      http.StatusNotFound,
		images.ErrScanSkipped:     http.StatusConflict,
		clients.ErrScanningPaused: http.StatusConflict,
	}
)

func GetScanFindings(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	image := imagedata.RegistryImage{Repository: params.Get(constants.ImagesNameParam), Digest: params.Get(constants.ImagesDigestParam)}
	query, ok := findingsQuery(params)
	if !ok || !imagedata.ValidDigest(image.Digest) {
		badScanRequest(w, constants.InfoImagesBadFindings)
		return
	}
	readScan(w, r, image.Repository, constants.InfoImagesFindingsRead, func(ctx context.Context, svc *images.Collector) (any, error) {
		return svc.Findings(ctx, image, query)
	})
}

func GetScanDiff(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	repository, a, b := params.Get(constants.ImagesNameParam), params.Get(constants.UsageParamA), params.Get(constants.UsageParamB)
	if !imagedata.ValidDigest(a) || !imagedata.ValidDigest(b) || a == b {
		badScanRequest(w, constants.InfoImagesBadScanDiff)
		return
	}
	readScan(w, r, repository, constants.InfoImagesScansCompared, func(ctx context.Context, svc *images.Collector) (any, error) {
		return svc.ScanDiff(ctx, repository, a, b)
	})
}

func PostScan(w http.ResponseWriter, r *http.Request) {
	var image imagedata.RegistryImage
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, base.MaxRequestBodySize)).Decode(&image) != nil ||
		!images.ValidRepository(image.Repository) || !imagedata.ValidDigest(image.Digest) {
		badScanRequest(w, constants.InfoImagesBadScan)
		return
	}
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesScannerTimeout)
	defer cancel()
	if err := svc.RequestScan(ctx, image); err != nil {
		scanFailed(w, r, err)
		return
	}
	responseutils.SendResponse(w, http.StatusAccepted, response.OperationSuccess, string(constants.InfoImagesScanRequested), nil)
}

func readScan(
	w http.ResponseWriter, r *http.Request, repository string, message messages.Message,
	read func(context.Context, *images.Collector) (any, error),
) {
	if !images.ValidRepository(repository) {
		badScanRequest(w, constants.InfoImagesBadRepository)
		return
	}
	svc := service.Load()
	if svc == nil {
		unavailable(w)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), constants.ImagesScannerTimeout)
	defer cancel()
	data, err := read(ctx, svc)
	if err != nil {
		scanFailed(w, r, err)
		return
	}
	send(w, r, data, message)
}

func badScanRequest(w http.ResponseWriter, message messages.Message) {
	responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, string(message), nil)
}

// scanFailed tells a refusal from a fault: an unreachable scanner never answers an empty list.
func scanFailed(w http.ResponseWriter, r *http.Request, err error) {
	for refusal, status := range scanRefusals {
		if errors.Is(err, refusal) {
			responseutils.SendResponse(w, status, response.OperationError, refusal.Error(), nil)
			return
		}
	}
	if !errors.Is(err, images.ErrScannerFailed) {
		readFailed(w, r, err)
		return
	}
	constants.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(
		fmt.Sprintf(string(constants.WarnImagesReadFailed), r.URL.RequestURI(), err))
	w.Header().Set(constants.HeaderRetryAfter, strconv.Itoa(constants.ImagesRetryAfterSec))
	responseutils.SendResponse(w, http.StatusServiceUnavailable, response.OperationError, string(constants.InfoImagesScannerDown), nil)
}

func findingsQuery(params url.Values) (imagedata.ScanFindingsQuery, bool) {
	offset, okOffset := number(params.Get(constants.ImagesOffsetParam), constants.DefaultInitValue)
	limit, okLimit := number(params.Get(constants.ImagesLimitParam), imagedata.DefaultScanPage)
	query := imagedata.ScanFindingsQuery{Offset: offset, Limit: limit, Severity: params.Get(constants.ImagesSeverityParam)}
	return query, okOffset && okLimit && offset >= constants.DefaultInitValue && limit > constants.DefaultInitValue &&
		limit <= imagedata.MaxScanPage && slices.Contains(severities, query.Severity)
}

func number(text string, fallback int) (int, bool) {
	if text == constants.EmptyString {
		return fallback, true
	}
	value, err := strconv.Atoi(text)
	return value, err == nil
}
