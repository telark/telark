package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	sessionclient "github.com/telark/telark/internal/api/clients/auth/session"
	apiconstants "github.com/telark/telark/internal/api/constants"
	userresource "github.com/telark/telark/internal/api/resources/user"
	"github.com/telark/telark/services/auth/internal/constants"
	authhandler "github.com/telark/telark/services/auth/internal/handlers/auth"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	adminPassword  = "correct-horse-battery"
	adminPathRoot  = "/api/v1/auth/admin/"
	passwordBody   = `{"password":"` + adminPassword + `"}`
	exporterRefuse = "the new password must be 12 to 72 bytes"
)

// The exporter's two admin routes answer status; every other call goes to the shared fake, which holds admin.
type adminExporter struct {
	status int
	got    []byte
	rest   *testutil.FakeExporter
}

func (a *adminExporter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, adminPathRoot) {
		a.rest.ServeHTTP(w, r)
		return
	}
	a.got = make([]byte, r.ContentLength)
	_, _ = r.Body.Read(a.got)
	w.WriteHeader(a.status)
	_ = json.NewEncoder(w).Encode(map[string]any{"status": a.status, "message": exporterRefuse})
}

func stubAdminExporter(t *testing.T, status int, withAdmin bool) *adminExporter {
	t.Helper()
	users := map[string]*userresource.User{}
	if withAdmin {
		users[constants.AdminUserName] = &userresource.User{ID: constants.AdminUserName,
			Status: userresource.UserStatus{Phase: string(userresource.AccountPhaseActive)}}
	}
	t.Setenv(constants.EnvRPName, rpName)
	stub := &adminExporter{status: status, rest: &testutil.FakeExporter{Users: users}}
	testutil.StubBackend(t, stub)
	return stub
}

func TestLoginPassword(t *testing.T) {
	t.Setenv(apiconstants.EnvSessionCookieHostPrefix, "false")
	stub := stubAdminExporter(t, http.StatusCreated, true)
	rec := httptest.NewRecorder()
	authhandler.LoginPassword(rec, jsonReq(passwordBody))
	testutil.Equal(t, "status", rec.Code, http.StatusOK)
	testutil.Equal(t, "user in the reply", strings.Contains(rec.Body.String(), `"user"`), true)
	cookies := rec.Result().Cookies()
	if len(cookies) != oneCookie || cookies[firstCookieAt].Name != apiconstants.CookieSession {
		t.Fatalf("cookies = %+v", cookies)
	}
	var sent sessionclient.AdminSessionRequest
	if err := json.Unmarshal(stub.got, &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Password != adminPassword || sent.Session == nil || sent.Session.UserID != constants.AdminUserName ||
		sent.Session.SessionToken != cookies[firstCookieAt].Value {
		t.Fatalf("relayed %+v", sent)
	}
}

// Every refusal keeps the password out of the reply; a wrong one is the generic 401.
func TestLoginPasswordRefusals(t *testing.T) {
	cases := []struct {
		name      string
		exporter  int
		withAdmin bool
		body      string
		want      int
	}{
		{"wrong password", http.StatusUnauthorized, true, passwordBody, http.StatusUnauthorized},
		{"exporter fault", http.StatusInternalServerError, true, passwordBody, http.StatusInternalServerError},
		{"not a string", http.StatusCreated, true, `{"password":7}`, http.StatusBadRequest},
		{"no admin", http.StatusCreated, false, passwordBody, http.StatusNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubAdminExporter(t, tc.exporter, tc.withAdmin)
			rec := httptest.NewRecorder()
			authhandler.LoginPassword(rec, jsonReq(tc.body))
			testutil.Equal(t, "status", rec.Code, tc.want)
			testutil.Equal(t, "password in the reply", strings.Contains(rec.Body.String(), adminPassword), false)
			testutil.Equal(t, "cookie set", len(rec.Result().Cookies()), 0)
			if tc.want == http.StatusUnauthorized {
				testutil.Equal(t, "generic message", strings.Contains(rec.Body.String(), string(constants.ErrPasswordLoginFailed)), true)
			}
		})
	}
}

func TestChangeAdminPassword(t *testing.T) {
	body := `{"currentPassword":"` + adminPassword + `","newPassword":"a-new-admin-password"}`
	cases := []struct {
		name     string
		exporter int
		body     string
		want     int
	}{
		{"changed", http.StatusOK, body, http.StatusOK},
		{"wrong current", http.StatusUnauthorized, body, http.StatusUnauthorized},
		{"refused new", http.StatusUnprocessableEntity, body, http.StatusUnprocessableEntity},
		{"exporter fault", http.StatusInternalServerError, body, http.StatusInternalServerError},
		{"not a string", http.StatusOK, `{"newPassword":7}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := stubAdminExporter(t, tc.exporter, true)
			rec := httptest.NewRecorder()
			authhandler.ChangeAdminPassword(rec, jsonReq(tc.body))
			testutil.Equal(t, "status", rec.Code, tc.want)
			testutil.Equal(t, "password in the reply", strings.Contains(rec.Body.String(), adminPassword), false)
			if tc.want == http.StatusUnprocessableEntity {
				testutil.Equal(t, "exporter's words", strings.Contains(rec.Body.String(), exporterRefuse), true)
			}
			if tc.want == http.StatusOK {
				var sent sessionclient.AdminPasswordChange
				if err := json.Unmarshal(stub.got, &sent); err != nil || sent.CurrentPassword != adminPassword {
					t.Fatalf("relayed %s, err %v", stub.got, err)
				}
			}
		})
	}
}
