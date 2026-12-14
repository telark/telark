package planhandlers

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	planseps "github.com/telark/telark/internal/rest/endpoints/plans"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection"
	handlers "github.com/telark/telark/services/discovery/internal/handlers/plans/protection"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

const (
	keepReportsTypo = "yes"
	notFoundBody    = `{"status":404}`
	updateBody      = `{"name":"p"}`
)

// The refusal comes before the plan lock and the exporter, so a typo never deletes the reports.
func TestClearRefusesAnInvalidKeepReports(t *testing.T) {
	handlers.InitService(protection.NewService(protection.ServiceDeps{
		Applier:        nil,
		ResolveApps:    nil,
		Exporter:       nil,
		Dyn:            nil,
		ListNamespaces: nil,
		Reports:        nil,
		Logger:         nil,
		Notifier:       nil,
	}))
	t.Cleanup(func() { handlers.InitService(nil) })
	req := planRequest(http.MethodDelete, "")
	req.URL.RawQuery = url.Values{planseps.QueryKeepReports: {keepReportsTypo}}.Encode()

	rec := httptest.NewRecorder()
	handlers.Clear(rec, req)
	testutil.Equal(t, "status", rec.Code, http.StatusBadRequest)
}

// A plan the exporter no longer has answers 404 before anything is cleaned up or changed.
func TestClearAndUpdateAnswerNotFoundForAMissingPlan(t *testing.T) {
	prev := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNotFound, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(notFoundBody))}, nil
	})
	handlers.InitService(protection.NewService(protection.ServiceDeps{
		Applier:        nil,
		ResolveApps:    nil,
		Exporter:       clients.NewProtectionPlanClient(),
		Dyn:            nil,
		ListNamespaces: nil,
		Reports:        nil,
		Logger:         nil,
		Notifier:       nil,
	}))
	t.Cleanup(func() {
		http.DefaultTransport = prev
		handlers.InitService(nil)
	})

	cases := []struct {
		name    string
		handler http.HandlerFunc
		method  string
		body    string
	}{
		{"clear", handlers.Clear, http.MethodDelete, ""},
		{"update", handlers.Update, http.MethodPost, updateBody},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c.handler(rec, planRequest(c.method, c.body))
			testutil.Equal(t, "status", rec.Code, http.StatusNotFound)
		})
	}
}
