package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	confighandler "github.com/telark/telark/services/auth/internal/handlers/config"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

// The public config reports the flags the service loaded at startup; without RBAC, self-registration
// and OIDC read as off even when the stored config turns them on.
func TestPublicConfigReportsCapabilities(t *testing.T) {
	testutil.StubBackend(t, &testutil.FakeExporter{Config: selfRegistrationOn()})
	awaitSelfRegistration(t, true)
	for _, rbac := range []string{"true", "false"} {
		for _, plans := range []string{"true", "false"} {
			t.Run(rbac+"/"+plans, func(t *testing.T) {
				loadCapabilities(t, rbac, plans)
				rec := httptest.NewRecorder()
				confighandler.GetConfig(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, testPath, nil))
				var body struct {
					Data map[string]json.RawMessage `json:"data"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatalf("decode public config: %v", err)
				}
				testutil.Equal(t, "capabilities", string(body.Data[constants.JSONKeyCapabilities]),
					`{"rbac":`+rbac+`,"protectionPlans":`+plans+`}`)
				testutil.Equal(t, "self-registration", string(body.Data[constants.JSONKeySelfRegEnabled]), rbac)
				testutil.Equal(t, "oidc", string(body.Data[constants.JSONKeyOIDCEnabled]), "false")
			})
		}
	}
}

func loadCapabilities(t *testing.T, rbac, plans string) {
	t.Helper()
	t.Setenv(constants.EnvRBACEnabled, rbac)
	t.Setenv(constants.EnvProtectionPlansEnabled, plans)
	if err := config.LoadCapabilities(); err != nil {
		t.Fatalf("LoadCapabilities: %v", err)
	}
}
