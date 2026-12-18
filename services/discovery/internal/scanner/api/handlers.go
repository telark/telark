package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/gorilla/mux"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
	"github.com/telark/telark/services/discovery/internal/scanner/scan"
)

var severities = []string{
	constants.EmptyString, imagedata.SeverityCritical, imagedata.SeverityHigh, imagedata.SeverityMedium, imagedata.SeverityLow,
	imagedata.SeverityUnknown,
}

func (s *server) findings(w http.ResponseWriter, r *http.Request) {
	asked, ok := pageOf(r.URL.Query())
	if !ok {
		refuse(w, http.StatusBadRequest, constants.RefusedPage)
		return
	}
	report, ok := s.report(w, mux.Vars(r)[constants.ParamDigest])
	if !ok {
		return
	}
	items := report.Findings
	if asked.severity != constants.EmptyString {
		items = slices.DeleteFunc(items, func(f imagedata.ScanFinding) bool { return f.Severity != asked.severity })
	}
	start := min(asked.offset, len(items))
	send(w, http.StatusOK, constants.InfoFindings, imagedata.ScanFindingsPage{
		Digest: report.Digest, Summary: report.Summary, Total: len(items), Offset: asked.offset,
		Items: append([]imagedata.ScanFinding{}, items[start:min(start+asked.limit, len(items))]...),
	})
}

// diff answers only for two scanned versions: one that was never matched would make every finding look introduced.
func (s *server) diff(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	a, ok := s.report(w, query.Get(constants.ParamA))
	if !ok {
		return
	}
	b, ok := s.report(w, query.Get(constants.ParamB))
	if !ok {
		return
	}
	for _, report := range []*imagedata.ScanReport{a, b} {
		if report.Summary.State != imagedata.ScanScanned {
			unscanned(w, report.Digest)
			return
		}
	}
	send(w, http.StatusOK, constants.InfoDiff, scan.Compare(a, b))
}

func (s *server) queue(w http.ResponseWriter, r *http.Request) {
	var image imagedata.RegistryImage
	if json.NewDecoder(r.Body).Decode(&image) != nil || !imagedata.ValidDigest(image.Digest) {
		refuse(w, http.StatusBadRequest, constants.RefusedBody)
		return
	}
	conf, err := s.settings.Scans.Config(r.Context())
	if err == nil && !conf.Enabled {
		refuse(w, http.StatusConflict, constants.RefusedPaused)
		return
	}
	held := false
	if err == nil {
		held, err = s.settings.Scans.Queue(r.Context(), image)
	}
	switch {
	case err != nil:
		responseutils.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, string(constants.FailedQueue), nil, err)
	case !held:
		responseutils.SendResponse(w, http.StatusNotFound, response.OperationNotFound, string(constants.RefusedInventory), nil)
	default:
		send(w, http.StatusAccepted, constants.InfoQueued, nil)
	}
}

func (s *server) pulls(w http.ResponseWriter, _ *http.Request) {
	send(w, http.StatusOK, constants.InfoPulls, imagedata.ScanPulls{Repositories: s.settings.Pulls.Waiting()})
}

func (s *server) answer(w http.ResponseWriter, r *http.Request) {
	var given imagedata.ScanPullToken
	if json.NewDecoder(r.Body).Decode(&given) != nil {
		refuse(w, http.StatusBadRequest, constants.RefusedBody)
		return
	}
	if !s.settings.Pulls.Answer(given) {
		refuse(w, http.StatusConflict, constants.RefusedPull)
		return
	}
	send(w, http.StatusOK, constants.InfoPullAnswered, nil)
}

func (s *server) report(w http.ResponseWriter, digest string) (*imagedata.ScanReport, bool) {
	if !imagedata.ValidDigest(digest) {
		refuse(w, http.StatusBadRequest, constants.RefusedDigest)
		return nil, false
	}
	report, err := s.settings.Reports.Report(digest)
	if err != nil {
		responseutils.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, string(constants.FailedRead), nil, err)
		return nil, false
	}
	if report == nil {
		unscanned(w, digest)
		return nil, false
	}
	return report, true
}

func unscanned(w http.ResponseWriter, digest string) {
	responseutils.SendResponse(w, http.StatusNotFound, response.OperationNotFound, fmt.Sprintf(string(constants.RefusedUnscanned), digest), nil)
}

func pageOf(query url.Values) (page, bool) {
	offset, okOffset := number(query.Get(constants.ParamOffset), constants.DefaultInitValue)
	limit, okLimit := number(query.Get(constants.ParamLimit), imagedata.DefaultScanPage)
	asked := page{offset: offset, limit: min(limit, imagedata.MaxScanPage), severity: query.Get(constants.ParamSeverity)}
	return asked, okOffset && okLimit && slices.Contains(severities, asked.severity)
}

func number(text string, fallback int) (int, bool) {
	if text == constants.EmptyString {
		return fallback, true
	}
	value, err := strconv.Atoi(text)
	return value, err == nil && value >= constants.DefaultInitValue
}
