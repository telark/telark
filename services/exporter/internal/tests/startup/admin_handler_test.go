package startup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	authdata "github.com/telark/telark/internal/api/auth"
	sessionclient "github.com/telark/telark/internal/api/clients/auth/session"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	"github.com/telark/telark/services/exporter/internal/constants"
	adminhandler "github.com/telark/telark/services/exporter/internal/handlers/auth/admin"
	sessionutils "github.com/telark/telark/services/exporter/internal/utils/auth/session"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
)

const sessionToken = "admin-session-token"

func serve(t *testing.T, handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body)))
	return w
}

func sessionBody(t *testing.T, password string) string {
	t.Helper()
	now := time.Now().UTC()
	raw, err := json.Marshal(map[string]any{constants.InitialAdminPasswordKey: password, constants.AdminSessionField: authdata.Session{
		SessionToken:     sessionToken,
		UserID:           constants.AdminUserName,
		CreatedTimestamp: now.Format(time.RFC3339),
		ExpiresTimestamp: now.Add(time.Hour).Format(time.RFC3339),
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestCreateAdminSession(t *testing.T) {
	client := installAdminWorld(t, adminHash(t), nil)
	// The session create reads the bootstrap status; an install without a pinned account holds an empty one.
	config := v1alpha1.TelarkConfigMetadata
	mustCreate(t, client, gvrOf(config), config.Namespace, crd(config, v1alpha1.TelarkConfigSingleton, map[string]any{}))
	handler := adminhandler.CreateAdminSession(performance.NewOptimizer(redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})))

	cases := []struct {
		name, body string
		status     int
	}{
		{"wrong password", sessionBody(t, newPassword), http.StatusUnauthorized},
		{"no session", `{"password":"` + adminPassword + `"}`, http.StatusBadRequest},
		{"unknown key", `{"password":"x","extra":1}`, http.StatusBadRequest},
		{"not json", `{`, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		if w := serve(t, handler, tc.body); w.Code != tc.status {
			t.Fatalf("%s: status %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
	}
	if exists(t, client, sessionMD, sessionutils.SessionName(sessionToken)) {
		t.Fatal("a refused request made a session")
	}

	if w := serve(t, handler, sessionBody(t, adminPassword)); w.Code >= http.StatusBadRequest {
		t.Fatalf("right password: status %d: %s", w.Code, w.Body)
	}
	if !exists(t, client, sessionMD, sessionutils.SessionName(sessionToken)) {
		t.Fatal("no admin session stored")
	}

	failOn(client, verbGet, constants.SecretResource, errBoom)
	if w := serve(t, handler, sessionBody(t, adminPassword)); w.Code != http.StatusInternalServerError {
		t.Fatalf("unreadable credential: status %d", w.Code)
	}
}

func TestChangeAdminPasswordHandler(t *testing.T) {
	change := func(current, next string) string {
		raw, err := json.Marshal(sessionclient.AdminPasswordChange{CurrentPassword: current, NewPassword: next})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	installAdminWorld(t, adminHash(t), nil)
	cases := []struct {
		name, body string
		status     int
	}{
		{"wrong current", change(newPassword, newPassword), http.StatusUnauthorized},
		{"too short", change(adminPassword, "short"), http.StatusUnprocessableEntity},
		{"unknown key", `{"currentPassword":"x","other":"y"}`, http.StatusBadRequest},
		{"not json", `{`, http.StatusUnprocessableEntity},
		{"changed", change(adminPassword, newPassword), http.StatusOK},
	}
	for _, tc := range cases {
		w := serve(t, adminhandler.ChangeAdminPassword, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: status %d, want %d: %s", tc.name, w.Code, tc.status, w.Body)
		}
		if strings.Contains(w.Body.String(), adminPassword) || strings.Contains(w.Body.String(), newPassword) {
			t.Fatalf("%s: the reply quotes a password", tc.name)
		}
	}
}
