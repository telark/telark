package routes

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	authdata "github.com/telark/telark/internal/api/auth"
	"github.com/telark/telark/internal/api/clients/auth/session"
)

// Each call reaches its exporter route with its verb, and the body decodes back into the type sent.
func TestAdminPasswordCalls(t *testing.T) {
	cases := []struct {
		name, method, path string
		send               func(*session.Client)
		check              func(*testing.T, []byte)
	}{
		{"admin session", http.MethodPost, "/api/v1/auth/admin/sessions",
			func(c *session.Client) {
				c.CreateAdminSession(&session.AdminSessionRequest{Password: "pw", Session: &authdata.Session{UserID: userID}})
			},
			func(t *testing.T, raw []byte) {
				var got session.AdminSessionRequest
				if err := json.Unmarshal(raw, &got); err != nil || got.Password != "pw" || got.Session == nil || got.Session.UserID != userID {
					t.Fatalf("body = %s, err %v", raw, err)
				}
			}},
		{"password change", http.MethodPut, "/api/v1/auth/admin/password",
			func(c *session.Client) {
				c.ChangeAdminPassword(&session.AdminPasswordChange{CurrentPassword: "old", NewPassword: "new"})
			},
			func(t *testing.T, raw []byte) {
				var got session.AdminPasswordChange
				if err := json.Unmarshal(raw, &got); err != nil || got.CurrentPassword != "old" || got.NewPassword != "new" {
					t.Fatalf("body = %s, err %v", raw, err)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := session.NewClient()
			var method, path string
			var body []byte
			c.GetHTTPClient().Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				method, path = r.Method, r.URL.Path
				body, _ = io.ReadAll(r.Body)
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(okBody)), Header: http.Header{}}, nil
			})
			tc.send(c)
			if method != tc.method || path != tc.path {
				t.Fatalf("sent %s %s, want %s %s", method, path, tc.method, tc.path)
			}
			tc.check(t, body)
		})
	}
}
