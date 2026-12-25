package routes

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	authdata "github.com/telark/telark/internal/api/auth"
	"github.com/telark/telark/internal/api/clients/accessroles"
	"github.com/telark/telark/internal/api/clients/auth/passkey"
	"github.com/telark/telark/internal/api/clients/auth/session"
	"github.com/telark/telark/internal/api/clients/categories"
	"github.com/telark/telark/internal/api/clients/config"
	"github.com/telark/telark/internal/api/clients/groups"
	"github.com/telark/telark/internal/api/clients/notifications"
	"github.com/telark/telark/internal/api/clients/plans/protection"
	"github.com/telark/telark/internal/api/clients/users"
	"github.com/telark/telark/internal/api/constants"
	planseps "github.com/telark/telark/internal/api/endpoints/plans"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
)

const (
	none             = ""
	userID           = "user-1"
	credentialID     = "cred/+a=="
	escapedCred      = "cred%2F+a=="
	credentialHeader = "X-Credential-ID"
	scope            = "plan environments&x=1"
	groupID          = "g-1"
	finalizerName    = "telark.io/group-cleanup"
	notificationID   = "n-1"
	planID           = "plan-1"
	planPath         = "/api/v1/protectionplans/" + planID
	planName         = "freeze-orders"
	deviceName       = "laptop"
	secretToken      = "raw-token"
	okBody           = `{"status":200,"data":{"items":[]}}`
	versionedConfig  = `{"status":200,"data":{"metadata":{"resourceVersion":"7"}}}`
	versionedPrefix  = `{"metadata":{"resourceVersion":"7"},"spec":`
	clusterVersion   = "v1.37.0"
	roleID           = "r-1"
	fieldName        = "name"
	nameNeedle       = `"name":"` + planName + `"`
	groupPath        = "/api/v1/groups/" + groupID
	groupCleanupPath = "/api/v1/cleanup/groups/" + groupID
	rolePath         = "/api/v1/accessroles/" + roleID
	userPath         = "/api/v1/users/" + userID
	viewBody         = `{"status":200,"data":{"name":"g-1","finalizers":["telark.io/group-cleanup"]}}`
	viewsBody        = `{"status":200,"data":{"items":[{"name":"g-1"}]}}`
)

type request struct {
	method, path, query, credential string
	body                            string
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func capture(got *request) roundTripFunc {
	return func(r *http.Request) (*http.Response, error) {
		*got = request{
			method: r.Method, path: r.URL.EscapedPath(), query: r.URL.RawQuery,
			credential: r.Header.Get(credentialHeader),
		}
		if r.Body != nil {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				return nil, err
			}
			got.body = string(body)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(okBody)), Header: http.Header{}}, nil
	}
}

type routeCase struct {
	name       string
	invoke     func(rt http.RoundTripper)
	method     string
	path       string
	query      string
	bodyNeedle string
}

func routeCases() []routeCase {
	return []routeCase{
		{"passkey by credential path", func(rt http.RoundTripper) {
			c := passkey.NewClient()
			c.GetHTTPClient().Transport = rt
			_, _ = c.GetPasskeyByUserAndCredentialID(userID, credentialID)
		}, http.MethodGet, "/api/v1/internal/auth/passkeys/" + escapedCred, none, none},
		{"passkey delete by credential path", func(rt http.RoundTripper) {
			c := passkey.NewClient()
			c.GetHTTPClient().Transport = rt
			c.DeletePasskeyByUserAndCredentialID(userID, credentialID, true)
		}, http.MethodDelete, "/api/v1/internal/auth/passkeys/" + escapedCred, none, "forceLastDelete"},
		{"sessions listed by user query", func(rt http.RoundTripper) {
			c := session.NewClient()
			c.GetHTTPClient().Transport = rt
			_, _ = c.ListSessionRefsByUser(userID)
		}, http.MethodGet, "/api/v1/auth/sessions", "user=" + userID, none},
		{"self session delete", func(rt http.RoundTripper) {
			c := session.NewClient()
			c.GetHTTPClient().Transport = rt
			c.DeleteSessionByToken(secretToken)
		}, http.MethodDelete, "/api/v1/auth/sessions/self", none, none},
		{"categories by scope query", func(rt http.RoundTripper) {
			c := categories.NewClient()
			c.GetHTTPClient().Transport = rt
			_, _ = c.GetCategoriesByScope(scope)
		}, http.MethodGet, "/api/v1/categories", "scope=plan+environments%26x%3D1", none},
		{"finalizer add is a put", func(rt http.RoundTripper) {
			c := groups.NewClient()
			c.GetHTTPClient().Transport = rt
			c.AddFinalizer(groupID, finalizerName)
		}, http.MethodPut, "/api/v1/cleanup/groups/" + groupID + "/finalizer", none, finalizerName},
		{"finalizer remove is a delete", func(rt http.RoundTripper) {
			c := groups.NewClient()
			c.GetHTTPClient().Transport = rt
			c.RemoveFinalizer(groupID, finalizerName)
		}, http.MethodDelete, "/api/v1/cleanup/groups/" + groupID + "/finalizer", none, finalizerName},
		{"notification read is a post", func(rt http.RoundTripper) {
			c := notifications.NewClient()
			c.GetHTTPClient().Transport = rt
			c.MarkRead(context.Background(), userID, notificationID)
		}, http.MethodPost, "/api/v1/notifications/" + notificationID + "/read", "userId=" + userID, none},
		{"plan delete sends no keepReports by default", func(rt http.RoundTripper) {
			c := protection.NewClient()
			c.GetHTTPClient().Transport = rt
			c.Delete(planID, false)
		}, http.MethodDelete, planPath, none, none},
		{"plan delete keeping reports", func(rt http.RoundTripper) {
			c := protection.NewClient()
			c.GetHTTPClient().Transport = rt
			c.Delete(planID, true)
		}, http.MethodDelete, planPath, "keepReports=true", none},
	}
}

func byIDCases() []routeCase {
	return []routeCase{
		{"cleanup view by id", func(rt http.RoundTripper) {
			c := groups.NewClient()
			c.GetHTTPClient().Transport = rt
			_, _ = c.GetCleanupViewByID(groupID)
		}, http.MethodGet, groupCleanupPath, none, none},
		{"cleanup views of a type", func(rt http.RoundTripper) {
			c := users.NewClient()
			c.GetHTTPClient().Transport = rt
			_, _ = c.ListCleanupViews()
		}, http.MethodGet, "/api/v1/cleanup/users", none, none},
		{"group delete by id", func(rt http.RoundTripper) {
			c := groups.NewClient()
			c.GetHTTPClient().Transport = rt
			c.DeleteGroupByID(groupID)
		}, http.MethodDelete, groupPath, none, none},
		{"access role delete by id", func(rt http.RoundTripper) {
			c := accessroles.NewClient()
			c.GetHTTPClient().Transport = rt
			c.DeleteAccessRoleByID(roleID)
		}, http.MethodDelete, rolePath, none, none},
		{"user delete by id", func(rt http.RoundTripper) {
			c := users.NewClient()
			c.GetHTTPClient().Transport = rt
			c.DeleteUserByID(userID)
		}, http.MethodDelete, userPath, none, none},
		{"group patch by id", func(rt http.RoundTripper) {
			c := groups.NewClient()
			c.GetHTTPClient().Transport = rt
			c.PatchGroupByID(groupID, map[string]any{fieldName: planName})
		}, http.MethodPatch, groupPath, none, nameNeedle},
		{"access role patch by id", func(rt http.RoundTripper) {
			c := accessroles.NewClient()
			c.GetHTTPClient().Transport = rt
			c.PatchAccessRoleByID(roleID, map[string]any{fieldName: planName})
		}, http.MethodPatch, rolePath, none, nameNeedle},
		{"user patch by id", func(rt http.RoundTripper) {
			c := users.NewClient()
			c.GetHTTPClient().Transport = rt
			c.PatchUserByID(userID, map[string]any{fieldName: planName})
		}, http.MethodPatch, userPath, none, nameNeedle},
	}
}

func bodyCases() []routeCase {
	return []routeCase{
		{"passkey create sends the passkey", func(rt http.RoundTripper) {
			c := passkey.NewClient()
			c.GetHTTPClient().Transport = rt
			c.CreatePasskeyByUser(userID, &authdata.Passkey{UserID: userID, DeviceName: deviceName}, authdata.Stamp{})
		}, http.MethodPost, "/api/v1/internal/auth/passkeys", none, `"deviceName":"` + deviceName + `"`},
		{"plan create sends the plan", func(rt http.RoundTripper) {
			c := protection.NewClient()
			c.GetHTTPClient().Transport = rt
			c.Create(userID, planseps.CreateProtectionPlanRequest{ID: planID, Name: planName})
		}, http.MethodPost, "/api/v1/protectionplans", none, nameNeedle},
		{"plan patch sends only what changes", func(rt http.RoundTripper) {
			c := protection.NewClient()
			c.GetHTTPClient().Transport = rt
			name := planName
			c.Patch(userID, planID, planseps.PatchProtectionPlanRequest{Name: &name})
		}, http.MethodPatch, planPath, none, `{` + nameNeedle + `}`},
	}
}

// The views come back decoded, so a cleanup pass reads each record's finalizers and refs.
func TestCleanupViewsDecode(t *testing.T) {
	reply := func(body string) roundTripFunc {
		return func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
		}
	}
	c := groups.NewClient()
	c.GetHTTPClient().Transport = reply(viewBody)
	view, err := c.GetCleanupViewByID(groupID)
	if err != nil || view == nil || view.Name != groupID || !view.HasFinalizer(finalizerName) {
		t.Fatalf("view = %+v, %v, want %s holding %s", view, err, groupID, finalizerName)
	}
	c.GetHTTPClient().Transport = reply(viewsBody)
	views, err := c.ListCleanupViews()
	if err != nil || len(views) != constants.SingleItem || views[constants.DefaultInitValue].Name != groupID {
		t.Fatalf("views = %+v, %v, want one view of %s", views, err, groupID)
	}
}

func TestClientsAddressResources(t *testing.T) {
	for _, tc := range slices.Concat(routeCases(), byIDCases(), bodyCases()) {
		t.Run(tc.name, func(t *testing.T) {
			var got request
			tc.invoke(capture(&got))
			if got.method != tc.method || got.path != tc.path || got.query != tc.query {
				t.Fatalf("got %s %s?%s, want %s %s?%s", got.method, got.path, got.query, tc.method, tc.path, tc.query)
			}
			if got.credential != none {
				t.Fatalf("%s header must not be sent, got %q", credentialHeader, got.credential)
			}
			if !strings.Contains(got.body, tc.bodyNeedle) {
				t.Fatalf("body %q does not contain %q", got.body, tc.bodyNeedle)
			}
		})
	}
}

func TestSelfSessionHeaderNeverCarriesTheRawToken(t *testing.T) {
	var sent string
	c := session.NewClient()
	c.GetHTTPClient().Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sent = r.Header.Get(constants.HeaderSessionToken)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(okBody)), Header: http.Header{}}, nil
	})
	c.PatchSessionByToken(secretToken, map[string]any{})
	if sent != authdata.SessionName(secretToken) {
		t.Fatalf("header = %q, want the session name", sent)
	}
}

// The exporter lists different services on the two config writes, so each client call keeps to its own route,
// under the version it just read.
func TestConfigWritesAddressTheirOwnRoute(t *testing.T) {
	cases := []struct {
		name       string
		invoke     func(c *config.Client)
		path, body string
	}{
		{"the whole config", func(c *config.Client) {
			c.PatchConfig(map[string]any{telarkconfig.FieldSelfRegistration: true})
		}, "/api/v1/config", versionedPrefix + `{"selfRegistration":true}}`},
		{"the cluster view key", func(c *config.Client) {
			c.PatchCluster(telarkconfig.Cluster{Version: clusterVersion})
		}, "/api/v1/config/cluster", versionedPrefix + `{"cluster":{"version":"` + clusterVersion + `"}}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var patched request
			c := config.NewClient()
			c.GetHTTPClient().Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet {
					body := io.NopCloser(strings.NewReader(versionedConfig))
					return &http.Response{StatusCode: http.StatusOK, Body: body, Header: http.Header{}}, nil
				}
				return capture(&patched)(r)
			})
			tc.invoke(c)
			if patched.method != http.MethodPatch || patched.path != tc.path {
				t.Fatalf("got %s %s, want PATCH %s", patched.method, patched.path, tc.path)
			}
			if strings.TrimSpace(patched.body) != tc.body {
				t.Fatalf("body = %s, want %s", patched.body, tc.body)
			}
		})
	}
}
