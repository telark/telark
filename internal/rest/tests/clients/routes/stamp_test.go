package routes

import (
	"io"
	"net/http"
	"strings"
	"testing"

	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/clients/auth/passkey"
	"github.com/telark/telark/internal/rest/clients/auth/session"
	bootstrapclient "github.com/telark/telark/internal/rest/clients/bootstrap"
	"github.com/telark/telark/internal/rest/clients/users"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
)

const (
	stampGeneration = "7"
	stampLink       = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
)

// The writes the exporter fences carry the ceremony's stamp, and none when the account isn't the pinned one.
func TestFencedWritesCarryTheStamp(t *testing.T) {
	writes := map[string]func(http.RoundTripper, authdata.Stamp){
		"passkey create": func(rt http.RoundTripper, stamp authdata.Stamp) {
			c := passkey.NewClient()
			c.GetHTTPClient().Transport = rt
			c.CreatePasskeyByUser(userID, &authdata.Passkey{UserID: userID}, stamp)
		},
		"session create": func(rt http.RoundTripper, stamp authdata.Stamp) {
			c := session.NewClient()
			c.GetHTTPClient().Transport = rt
			c.CreateSessionByUser(userID, &authdata.Session{UserID: userID}, stamp)
		},
		"co-signed passkey": func(rt http.RoundTripper, stamp authdata.Stamp) {
			c := bootstrapclient.NewClient()
			c.GetHTTPClient().Transport = rt
			c.AddPasskey(bootstrapeps.AddPasskeyBody{Passkey: authdata.Passkey{UserID: userID}}, stamp)
		},
		"identity patch": func(rt http.RoundTripper, stamp authdata.Stamp) {
			c := users.NewClient()
			c.GetHTTPClient().Transport = rt
			c.PatchUserByIDStamped(userID, map[string]any{"identities": []any{}}, stamp)
		},
	}
	stamps := map[string]authdata.Stamp{
		"stamped":        {Generation: stampGeneration},
		"through a link": {Generation: stampGeneration, Link: stampLink},
		"unstamped":      {},
	}
	for name, send := range writes {
		for kind, stamp := range stamps {
			t.Run(name+" "+kind, func(t *testing.T) {
				var generation, link []string
				send(roundTripFunc(func(r *http.Request) (*http.Response, error) {
					generation, link = r.Header.Values(dataconstants.HeaderAuthGeneration), r.Header.Values(dataconstants.HeaderAuthLink)
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(okBody)), Header: http.Header{}}, nil
				}), stamp)
				if strings.Join(generation, ",") != stamp.Generation || strings.Join(link, ",") != stamp.Link {
					t.Fatalf("stamp sent = %v, %v, want %+v", generation, link, stamp)
				}
			})
		}
	}
}
