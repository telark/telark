package api

import (
	"bytes"
	"io"
	"net/http"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/messages"
	"github.com/telark/telark/internal/rest/base"
	scannereps "github.com/telark/telark/internal/rest/endpoints/scanner"
	statuseps "github.com/telark/telark/internal/rest/endpoints/status"
	statushandler "github.com/telark/telark/internal/rest/handlers/status"
	"github.com/telark/telark/internal/rest/response"
	"github.com/telark/telark/internal/rest/router"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
)

func NewServer(settings Settings) *http.Server {
	s := &server{settings: settings, verifier: xauthz.NewRequestVerifier(settings.SigningKey)}
	probe := statushandler.NewProbeHandler(
		string(statuseps.ReadinessCheck),
		func(*http.Request) bool { return settings.Ready() },
		statushandler.Messages{Ready: string(constants.InfoReady), NotReady: string(constants.InfoNotReady)},
	)
	return &http.Server{
		Addr: constants.ServerAddr,
		Handler: router.NewRouter([]router.Route{
			router.CreateRoute(base.Get, statuseps.LivenessCheck, probe),
			router.CreateRoute(base.Get, statuseps.ReadinessCheck, probe),
			router.CreateRoute(base.Get, scannereps.Diff, s.signed(s.diff)),
			router.CreateRoute(base.Get, scannereps.Findings, s.signed(s.findings)),
			router.CreateRoute(base.Post, scannereps.Scans, s.signed(s.queue)),
			router.CreateRoute(base.Get, scannereps.Pulls, s.signed(s.pulls)),
			router.CreateRoute(base.Post, scannereps.Pulls, s.signed(s.answer)),
		}),
		ReadHeaderTimeout: constants.ReadTimeout,
		ReadTimeout:       constants.ReadTimeout,
	}
}

// signed is the whole access check: the scanner has no ServiceAccount token, so it can't ask the API server who calls.
func (s *server) signed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, constants.MaxBodyBytes))
		if err != nil {
			refuse(w, http.StatusRequestEntityTooLarge, constants.RefusedBody)
			return
		}
		if !s.verifier.Verify(r.Method, r.URL.RequestURI(), body, r.Header.Get(imagedata.ScanSignatureHeader), time.Now()) {
			responseutils.SendResponse(w, http.StatusUnauthorized, response.OperationUnauthorized, string(constants.RefusedSignature), nil)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next(w, r)
	}
}

func refuse(w http.ResponseWriter, status int, message messages.Message) {
	responseutils.SendResponse(w, status, response.OperationError, string(message), nil)
}

func send(w http.ResponseWriter, status int, message messages.Message, data any) {
	responseutils.SendResponse(w, status, response.OperationSuccess, string(message), data)
}
