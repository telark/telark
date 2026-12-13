package bootstrap

import (
	"net/http"
	"testing"
	"time"

	dataconstants "github.com/telark/telark/internal/data/constants"
	bootstrapclient "github.com/telark/telark/internal/rest/clients/bootstrap"
	"github.com/telark/telark/internal/rest/response"
)

const (
	freezePath = "/api/v1/bootstrap/freeze"
	generation = 4
	linkDigest = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	linkWindow = 11 * time.Minute
	noWindow   = time.Duration(0)
	freezeBody = `{"requestId":"br-1"}`
	extendBody = `{"generation":4}`
	linkBody   = `{"generation":4,"linkDigest":"` + linkDigest + `","windowSeconds":660}`
)

func TestFreezeCallsSendTheirBodyToTheFreezeRoute(t *testing.T) {
	cases := []struct {
		name, method, body string
		call               func(*bootstrapclient.Client) *response.GenericResponse
	}{
		{"freeze", http.MethodPost, freezeBody, func(c *bootstrapclient.Client) *response.GenericResponse { return c.Freeze(requestID) }},
		{"extend", http.MethodPatch, extendBody, func(c *bootstrapclient.Client) *response.GenericResponse {
			return c.ExtendFreeze(generation, dataconstants.EmptyString, noWindow)
		}},
		{"hand to a link", http.MethodPatch, linkBody, func(c *bootstrapclient.Client) *response.GenericResponse {
			return c.ExtendFreeze(generation, linkDigest, linkWindow)
		}},
		{"thaw", http.MethodDelete, extendBody, func(c *bootstrapclient.Client) *response.GenericResponse { return c.Thaw(generation) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client, got := serve(t, okBody)
			if resp := tc.call(client); resp == nil || resp.Status != http.StatusOK {
				t.Fatalf("expected status %d, got %+v", http.StatusOK, resp)
			}
			if got.method != tc.method || got.path != freezePath || got.token != testServiceToken {
				t.Fatalf("expected %s %s as the service, got %s %s token=%q", tc.method, freezePath, got.method, got.path, got.token)
			}
			if got.body != tc.body {
				t.Fatalf("body = %s, want %s", got.body, tc.body)
			}
		})
	}
}

func TestFreezeResult(t *testing.T) {
	frozen, err := bootstrapclient.FreezeResult(&response.GenericResponse{Status: http.StatusOK,
		Data: map[string]any{"generation": generation}})
	if err != nil || frozen.Generation != generation {
		t.Fatalf("result = %+v, %v", frozen, err)
	}
	if _, err := bootstrapclient.FreezeResult(&response.GenericResponse{Status: http.StatusConflict, Message: refusal}); err == nil {
		t.Fatal("a refusal answered a freeze")
	}
}
