package planhandlers_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/telark/telark/internal/data/plans"
	"github.com/telark/telark/services/discovery/internal/core/plans/protection"
	protpolicies "github.com/telark/telark/services/discovery/internal/core/plans/protection/policies"
	handlers "github.com/telark/telark/services/discovery/internal/handlers/plans/protection"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
	discoveryfake "k8s.io/client-go/discovery/fake"
	k8stesting "k8s.io/client-go/testing"
)

func templatesAnswer(t *testing.T) handlers.TemplatesResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	handlers.GetTemplates(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/policytemplates", nil))
	testutil.Equal(t, "status", rec.Code, http.StatusOK)
	var body struct {
		Data handlers.TemplatesResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return body.Data
}

// The plan pages learn from the templates they load whether a plan will enforce or only record.
func TestTemplatesReportEnforcement(t *testing.T) {
	t.Cleanup(func() { handlers.InitService(nil) })
	noKyverno := protpolicies.NewPresence(&discoveryfake.FakeDiscovery{Fake: &k8stesting.Fake{}})
	cases := []struct {
		name string
		svc  *protection.Service
		want bool
	}{
		{"service not started", nil, false},
		{"kyverno absent", protection.NewService(protection.ServiceDeps{Presence: noKyverno}), false},
		{"kyverno assumed", protection.NewService(protection.ServiceDeps{}), true},
	}
	for _, tc := range cases {
		handlers.InitService(tc.svc)
		got := templatesAnswer(t)
		testutil.Equal(t, tc.name, got.EnforcementAvailable, tc.want)
		testutil.Equal(t, tc.name+" templates", len(got.Templates), len(plans.Templates))
	}
}
