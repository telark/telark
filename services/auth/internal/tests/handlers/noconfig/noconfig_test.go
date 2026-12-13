// The service config is loaded once per process, so a sign-in without one gets a package that never loads it.
package noconfig

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authdata "github.com/telark/telark/internal/data/auth"
	userresource "github.com/telark/telark/internal/data/resources/user"
	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	authhandler "github.com/telark/telark/services/auth/internal/handlers/auth"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	bootstrapID    = "u-boot"
	bootstrapEmail = "test@example.com"
	credential     = "credential"
	coseAlgES256   = -7
	ceremonyTTL    = 60
)

// A session is made from the service config: while that can't be loaded, the bootstrap account's sign-in stops at its
// start, with no challenge to sign and no ceremony cookie.
func TestBootstrapSignInStartsNoSessionWithoutAConfig(t *testing.T) {
	t.Setenv(constants.EnvRPName, constants.EmptyString)
	if err := webauthnhelper.InitWebAuthn(&config.WebAuthnConfig{RPName: "Test", ChallengeTimeout: ceremonyTTL}); err != nil {
		t.Fatal(err)
	}
	testutil.StubBackend(t, &testutil.FakeExporter{
		Users: map[string]*userresource.User{bootstrapID: {ID: bootstrapID, Email: bootstrapEmail, Bootstrap: true,
			Status: userresource.UserStatus{Phase: string(userresource.AccountPhaseActive)}}},
		Credentials: map[string][]authdata.Passkey{bootstrapID: {{
			UserID:       bootstrapID,
			CredentialID: base64.RawURLEncoding.EncodeToString([]byte(credential)),
			PublicKey:    base64.StdEncoding.EncodeToString(testutil.COSEKeyEC2(t, &testutil.NewP256Key(t).PublicKey, coseAlgES256)),
		}}},
	})
	body := strings.NewReader(`{"email":"` + bootstrapEmail + `"}`)
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", body)
	r.Header.Set(constants.HeaderContentType, constants.ContentTypeJSON)
	rec := httptest.NewRecorder()
	authhandler.LoginStart(rec, r)
	testutil.Equal(t, "start", rec.Code, http.StatusInternalServerError)
	testutil.Equal(t, "cookies", len(rec.Result().Cookies()), constants.DefaultInitValue)
	testutil.Equal(t, "challenge in the answer", strings.Contains(rec.Body.String(), "challenge\":"), false)
}
