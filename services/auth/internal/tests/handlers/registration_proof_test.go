package handlers

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	"github.com/golang-jwt/jwt/v5"
	telarkconfigresource "github.com/telark/telark/internal/data/resources/telarkconfig"
	userresource "github.com/telark/telark/internal/data/resources/user"
	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	oidchandler "github.com/telark/telark/services/auth/internal/handlers/oidc"
	passkeyhandler "github.com/telark/telark/services/auth/internal/handlers/passkey"
	oidchelper "github.com/telark/telark/services/auth/internal/helpers/oidc"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	bootstrapEmail       = "admin@example.com"
	newEmail             = "new@example.com"
	webauthnHost         = "example.com"
	webauthnUserPresent  = 0x01
	webauthnAttestedData = 0x40
	coseAlgES256         = -7
	pendingCredID        = "pending-cred"
	trustFileMode        = 0o600
)

// proofStub answers user lookups by email: the bootstrap and existing accounts
// exist, anything else is unknown; passkey lookups fail when asked to.
type proofStub struct {
	passkeyFailure bool
	created        []userresource.User
	deleted        int
}

func (s *proofStub) RoundTrip(r *http.Request) (*http.Response, error) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/api/v1/auth/sessions/self"):
		return envelope(http.StatusNotFound, nil)
	case strings.HasSuffix(r.URL.Path, "/api/v1/config"):
		return envelope(http.StatusOK, selfRegistrationOn())
	case strings.Contains(r.URL.Path, "passkeys"):
		if s.passkeyFailure {
			return envelope(http.StatusInternalServerError, nil)
		}
		return envelope(http.StatusOK, map[string]any{"items": []any{}})
	case strings.Contains(r.URL.Path, "by-email") && strings.Contains(r.URL.Path, "new"):
		if len(s.created) == constants.DefaultInitValue {
			return envelope(http.StatusNotFound, nil)
		}
		return envelope(http.StatusOK, s.created[constants.DefaultInitValue])
	case r.Method == http.MethodPatch:
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"status":200}`))}, nil
	case r.Method == http.MethodDelete:
		s.deleted++
		return envelope(http.StatusOK, nil)
	case r.Method == http.MethodPost:
		var user userresource.User
		if err := decodeInto(r, &user); err != nil {
			return nil, err
		}
		user.ID = "u-new"
		s.created = append(s.created, user)
		return envelope(http.StatusCreated, user)
	default:
		return envelope(http.StatusOK, userresource.User{ID: "uid", Email: "a@b.com"})
	}
}

// A bare email may only open a brand-new ReadOnly account: an existing account
// needs a session or an enrollment link, a bootstrap email is reserved for the
// operator, and a passkey lookup that failed never reads as "no passkeys".
func TestRegisterStartProofRules(t *testing.T) {
	t.Setenv(constants.EnvBootstrapAdmin, bootstrapEmail)
	if _, err := config.LoadBootstrapConfig(); err != nil {
		t.Fatalf("LoadBootstrapConfig: %v", err)
	}
	if err := webauthnhelper.InitWebAuthn(&config.WebAuthnConfig{RPName: "Test", ChallengeTimeout: 60}); err != nil {
		t.Fatalf("InitWebAuthn: %v", err)
	}
	cases := []struct {
		name           string
		body           string
		passkeyFailure bool
		status         int
		code           string
	}{
		{"bootstrap email is reserved", `{"email":"` + bootstrapEmail + `"}`, false, http.StatusForbidden, "email_reserved"},
		{"existing account without passkeys", emailBody, false, http.StatusUnauthorized, constants.EmptyString},
		{"existing account, passkey lookup down", emailBody, true, http.StatusUnauthorized, constants.EmptyString},
		{"unknown email self-registers", `{"email":"` + newEmail + `"}`, false, http.StatusOK, constants.EmptyString},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub := &proofStub{passkeyFailure: c.passkeyFailure}
			stubExporter(t, stub)
			awaitSelfRegistration(t, true)
			rec := httptest.NewRecorder()
			passkeyhandler.RegisterStart(rec, jsonReq(c.body))
			if rec.Code != c.status {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, c.status, rec.Body.String())
			}
			testutil.Equal(t, "code", refusalCode(t, rec), c.code)
			testutil.Equal(t, "accounts created at start", len(stub.created), constants.DefaultInitValue)
		})
	}
}

// Signs a "none" attestation for the challenge register/start issued, bound to the
// relying party the request host resolves to (example.com).
func registrationBody(t *testing.T, challenge, rpID string) string {
	t.Helper()
	rpIDHash := sha256.Sum256([]byte(rpID))
	authData := append(rpIDHash[:], webauthnUserPresent|webauthnAttestedData)
	authData = binary.BigEndian.AppendUint32(authData, constants.DefaultIncrementValue)
	authData = append(authData, make([]byte, constants.AAGUIDLength)...)
	authData = binary.BigEndian.AppendUint16(authData, uint16(len(pendingCredID)))
	authData = append(authData, pendingCredID...)
	authData = append(authData, testutil.COSEKeyEC2(t, &testutil.NewP256Key(t).PublicKey, coseAlgES256)...)
	att, err := cbor.Marshal(map[string]any{"fmt": constants.AttestationFormatNone, "authData": authData})
	if err != nil {
		t.Fatalf("cbor: %v", err)
	}
	clientData, err := json.Marshal(map[string]any{
		"type": constants.WebAuthnTypeCreate, "challenge": challenge, "origin": "http://" + webauthnHost,
	})
	if err != nil {
		t.Fatalf("client data: %v", err)
	}
	id := base64.RawURLEncoding.EncodeToString([]byte(pendingCredID))
	body, err := json.Marshal(map[string]any{"id": id, "rawId": id, "type": "public-key", "response": map[string]any{
		"attestationObject": base64.RawURLEncoding.EncodeToString(att),
		"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
	}})
	if err != nil {
		t.Fatalf("body: %v", err)
	}
	return string(body)
}

// A self-registration saves its account only when the ceremony finishes with a
// verified credential: a failed finish leaves no account (one whose passkey could
// not be saved is deleted again), a good one creates it ReadOnly.
func TestSelfRegistrationCreatesTheAccountAtFinish(t *testing.T) {
	t.Setenv(constants.EnvBootstrapAdmin, bootstrapEmail)
	if _, err := config.LoadBootstrapConfig(); err != nil {
		t.Fatalf("LoadBootstrapConfig: %v", err)
	}
	if err := webauthnhelper.InitWebAuthn(&config.WebAuthnConfig{RPName: "Test", ChallengeTimeout: 60}); err != nil {
		t.Fatalf("InitWebAuthn: %v", err)
	}
	cases := []struct {
		name           string
		rpID           string
		passkeyFailure bool
		status         int
		created        int
		deleted        int
	}{
		{"credential for another relying party", "evil.example", false, http.StatusUnauthorized,
			constants.DefaultInitValue, constants.DefaultInitValue},
		{"passkey not saved", webauthnHost, true, http.StatusInternalServerError,
			constants.DefaultIncrementValue, constants.DefaultIncrementValue},
		{"verified credential", webauthnHost, false, http.StatusCreated,
			constants.DefaultIncrementValue, constants.DefaultInitValue},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stub := &proofStub{passkeyFailure: c.passkeyFailure}
			stubExporter(t, stub)
			awaitSelfRegistration(t, true)
			rec := httptest.NewRecorder()
			passkeyhandler.RegisterStart(rec, jsonReq(`{"email":"`+newEmail+`"}`))
			testutil.Equal(t, "start", rec.Code, http.StatusOK)
			var start passkeyhandler.RegisterStartResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &start); err != nil {
				t.Fatalf("start body: %v", err)
			}

			finish := jsonReq(registrationBody(t, start.Options.Response.Challenge.String(), c.rpID))
			finish.Header.Set(constants.HeaderDeviceName, "laptop")
			finish.Header.Set(constants.HeaderDeviceType, "desktop")
			rec = httptest.NewRecorder()
			passkeyhandler.CreatePasskey(rec, finish)
			testutil.Equal(t, "finish", rec.Code, c.status)
			testutil.Equal(t, "accounts created", len(stub.created), c.created)
			testutil.Equal(t, "accounts deleted", stub.deleted, c.deleted)
			if c.created == c.deleted {
				return
			}
			created := stub.created[constants.DefaultInitValue]
			if created.Email != newEmail || created.Bootstrap || len(created.RoleRefs) != constants.DefaultIncrementValue ||
				*created.RoleRefs[constants.DefaultInitValue] != constants.BuiltInRoleReadOnly {
				t.Fatalf("self-registered user must be ReadOnly without the bootstrap marker, got %+v", created)
			}
		})
	}
}

func decodeInto(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

const (
	callbackClientID = "client"
	callbackKid      = "k-callback"
	callbackSubject  = "sub-callback"
	rsaKeyBits       = 2048
	suspendedEmail   = "test@example.com"
	// The UI matches these phrases, so they are pinned here rather than read from constants.
	bootstrapRefusal = "bootstrap administrator signs in with a passkey"
	suspendedRefusal = "account is suspended"
	exporterRefusal  = "the request names an unknown field"
)

// callbackExporter serves what a Google login reads: the OIDC config, the
// subject lookup (bound when byIdentity is set, and that user by id) and the user
// list an email match scans; it counts every write, since a refused login makes none.
type callbackExporter struct {
	byIdentity *userresource.User
	users      []*userresource.User
	refused    string
	mu         sync.Mutex
	writes     int
}

func (e *callbackExporter) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	reply := func(status int, data any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": status, "data": data})
	}
	switch {
	case strings.HasSuffix(r.URL.Path, "/config"):
		reply(http.StatusOK, map[string]any{telarkconfigresource.FieldOIDC: telarkconfigresource.OIDCConfig{
			Enabled: true, GoogleClientID: callbackClientID}})
	case strings.Contains(r.URL.Path, "by-identity") && e.byIdentity == nil:
		reply(http.StatusNotFound, nil)
	case strings.Contains(r.URL.Path, "by-identity"):
		reply(http.StatusOK, e.byIdentity)
	case e.byIdentity != nil && strings.HasSuffix(r.URL.Path, "/users/"+e.byIdentity.ID):
		reply(http.StatusOK, e.byIdentity)
	case r.Method == http.MethodGet:
		reply(http.StatusOK, map[string]any{"items": e.users})
	case e.refused != constants.EmptyString && strings.HasSuffix(r.URL.Path, e.refused):
		w.WriteHeader(http.StatusUnprocessableEntity)
		_ = json.NewEncoder(w).Encode(map[string]any{"status": http.StatusUnprocessableEntity, "message": exporterRefusal})
	default:
		e.mu.Lock()
		e.writes++
		e.mu.Unlock()
		reply(http.StatusOK, nil)
	}
}

// Signs a Google-shaped ID token for email with a key the mounted trust file pins.
func signedCallbackBody(t *testing.T, email string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, rsaKeyBits)
	if err != nil {
		t.Fatalf("rsa key: %v", err)
	}
	trust := filepath.Join(t.TempDir(), "googleJwkJson")
	jwks := fmt.Sprintf(`{"keys":[{"kty":"RSA","use":"sig","kid":%q,"alg":"RS256","n":%q,"e":"AQAB"}]}`,
		callbackKid, base64.RawURLEncoding.EncodeToString(key.N.Bytes()))
	if err := os.WriteFile(trust, []byte(jwks), trustFileMode); err != nil {
		t.Fatalf("trust file: %v", err)
	}
	t.Setenv(constants.EnvOIDCTrustFile, trust)
	t.Cleanup(oidchelper.StopJWKSRefresh)

	nonce, err := oidchelper.GenerateAndStoreNonce()
	if err != nil {
		t.Fatalf("nonce: %v", err)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, oidchelper.GoogleClaims{
		Email: email, EmailVerified: true, Nonce: nonce,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: constants.GoogleIssuer, Subject: callbackSubject,
			Audience: jwt.ClaimStrings{callbackClientID}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	})
	token.Header[constants.JWTHeaderKid] = callbackKid
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return fmt.Sprintf(`{"idToken":%q}`, signed)
}

// The bootstrap admin signs in with a passkey only: a Google login that resolves to
// it, through a subject bound before promotion or through its email, is refused
// with 403 and writes nothing (no identity attached, no session).
func TestGoogleCallbackRefusesTheBootstrapAdmin(t *testing.T) {
	bootstrap := &userresource.User{ID: "u-boot", Email: bootstrapEmail, Bootstrap: true,
		Status: userresource.UserStatus{Phase: string(userresource.AccountPhaseActive)},
		Identities: []*userresource.UserIdentity{{Provider: constants.IdentityProviderGoogle,
			Issuer: constants.GoogleIssuer, Subject: callbackSubject}}}
	cases := []struct {
		name    string
		backend *callbackExporter
	}{
		{"subject bound to the bootstrap admin", &callbackExporter{byIdentity: bootstrap}},
		{"email of the bootstrap admin", &callbackExporter{users: []*userresource.User{{ID: "u-boot", Email: bootstrapEmail, Bootstrap: true}}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testutil.StubBackend(t, c.backend)
			rec := httptest.NewRecorder()
			oidchandler.GoogleCallback(rec, jsonReq(signedCallbackBody(t, bootstrapEmail)))
			testutil.Equal(t, "status", rec.Code, http.StatusForbidden)
			testutil.Equal(t, "message", strings.Contains(rec.Body.String(), bootstrapRefusal), true)
			testutil.Equal(t, "code", refusalCode(t, rec), "bootstrap_passkey_only")
			c.backend.mu.Lock()
			defer c.backend.mu.Unlock()
			testutil.Equal(t, "writes", c.backend.writes, constants.DefaultInitValue)
		})
	}
}

// Suspension is named only after Google vouched for the caller, and the refused
// login gets no session.
func TestGoogleCallbackRefusesASuspendedAccount(t *testing.T) {
	backend := &callbackExporter{byIdentity: &userresource.User{ID: "u-susp", Email: suspendedEmail,
		Status: userresource.UserStatus{Phase: string(userresource.AccountPhaseSuspended)},
		Identities: []*userresource.UserIdentity{{Provider: constants.IdentityProviderGoogle,
			Issuer: constants.GoogleIssuer, Subject: callbackSubject}}}}
	testutil.StubBackend(t, backend)
	rec := httptest.NewRecorder()
	oidchandler.GoogleCallback(rec, jsonReq(signedCallbackBody(t, suspendedEmail)))
	testutil.Equal(t, "status", rec.Code, http.StatusForbidden)
	testutil.Equal(t, "message", strings.Contains(rec.Body.String(), suspendedRefusal), true)
	testutil.Equal(t, "code", refusalCode(t, rec), "account_suspended")
	backend.mu.Lock()
	defer backend.mu.Unlock()
	testutil.Equal(t, "writes", backend.writes, constants.DefaultInitValue)
}

// A write the exporter refuses fails the login with the exporter's own message, never the rest client's
// "HTTP 422: {...}" around it.
func TestGoogleCallbackRelaysAnExporterRefusal(t *testing.T) {
	t.Setenv(constants.EnvRPName, rpName)
	active := &userresource.User{ID: "u-active", Email: memberEmail,
		Status: userresource.UserStatus{Phase: string(userresource.AccountPhaseActive)},
		Identities: []*userresource.UserIdentity{{Provider: constants.IdentityProviderGoogle,
			Issuer: constants.GoogleIssuer, Subject: callbackSubject}}}
	createStatus := fmt.Sprintf(string(constants.ErrOIDCCreateUserStatus), http.StatusUnprocessableEntity, exporterRefusal)
	cases := []struct {
		name    string
		backend *callbackExporter
		want    string
	}{
		{"the account can't be created", &callbackExporter{refused: "/users"},
			fmt.Sprintf(string(constants.ErrOIDCJITProvisioningFailed), createStatus)},
		{"the session can't be saved", &callbackExporter{byIdentity: active, refused: "/sessions"},
			fmt.Errorf(string(constants.ErrOIDCCreateSessionFailed), fmt.Errorf(string(constants.ErrFailedCreateSession), exporterRefusal)).Error()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testutil.StubBackend(t, c.backend)
			rec := httptest.NewRecorder()
			oidchandler.GoogleCallback(rec, jsonReq(signedCallbackBody(t, memberEmail)))
			testutil.Equal(t, "status", rec.Code, http.StatusInternalServerError)
			testutil.Equal(t, "body", rec.Body.String(), fmt.Sprintf(`{"error":true,"message":%q}`, c.want)+"\n")
		})
	}
}
