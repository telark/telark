package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	userresource "github.com/telark/telark/internal/data/resources/user"
	"github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	passkeyhandler "github.com/telark/telark/services/auth/internal/handlers/passkey"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	webauthnhelper "github.com/telark/telark/services/auth/internal/helpers/webauthn"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

// registerStub backs an account that already holds a passkey: the session
// lookup answers as configured, the passkey list is never empty unless noPasskeys,
// and userDown fails every account lookup.
type registerStub struct {
	session    bool
	noPasskeys bool
	userDown   bool
	// The account is the pinned one, held frozen by an auth request.
	frozen bool
}

func (s registerStub) RoundTrip(r *http.Request) (*http.Response, error) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/api/v1/auth/sessions/self"):
		if !s.session {
			return envelope(http.StatusNotFound, nil)
		}
		return liveSession()
	case strings.Contains(r.URL.Path, "passkeys"):
		if s.noPasskeys {
			return envelope(http.StatusOK, map[string]any{"items": []*authdata.Passkey{}})
		}
		return envelope(http.StatusOK, map[string]any{
			"items": []*authdata.Passkey{{UserID: "uid", CredentialID: "cred"}},
		})
	case s.userDown:
		return envelope(http.StatusInternalServerError, nil)
	case s.frozen && strings.HasSuffix(r.URL.Path, "/api/v1/bootstrap"):
		at := time.Now().UTC()
		return envelope(http.StatusOK, telarkconfig.BootstrapStatus{UserID: stubUserID, PinnedAt: at.Format(time.RFC3339),
			Freeze: &telarkconfig.BootstrapFreeze{StartedAt: at.Format(time.RFC3339), ExpiresAt: at.Add(time.Minute).Format(time.RFC3339)}})
	default:
		return envelope(http.StatusOK, userresource.User{ID: "uid", Email: "a@b.com"})
	}
}

// A signed-in user opens a registration for a second passkey through its
// session, naming its own email or none; naming another account is refused,
// and without a session an account that already has passkeys is turned away.
func TestRegisterStartForExistingUser(t *testing.T) {
	if err := webauthnhelper.InitWebAuthn(&config.WebAuthnConfig{RPName: "Test", ChallengeTimeout: 60}); err != nil {
		t.Fatalf("InitWebAuthn: %v", err)
	}
	cases := []struct {
		name    string
		session bool
		body    string
		status  int
		code    string
	}{
		{"session without email", true, "", http.StatusOK, constants.EmptyString},
		{"session with own email", true, `{"email":"a@b.com"}`, http.StatusOK, constants.EmptyString},
		{"session naming another email", true, `{"email":"x@y.com"}`, http.StatusForbidden, "email_mismatch"},
		{"no session", false, `{"email":"a@b.com"}`, http.StatusUnauthorized, constants.EmptyString},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stubExporter(t, registerStub{session: c.session})
			r := jsonReq(c.body)
			if c.session {
				r.Header.Set(constants.HeaderSessionToken, "token")
			}
			rec := httptest.NewRecorder()
			passkeyhandler.RegisterStart(rec, r)
			if rec.Code != c.status {
				t.Fatalf("status = %d, want %d (body %s)", rec.Code, c.status, rec.Body.String())
			}
			testutil.Equal(t, "code", refusalCode(t, rec), c.code)
		})
	}
}

// A signed-in user mints a one-time enrollment link, stored only as its digest;
// presenting its token opens a registration for that user without a session, and
// opening one spends nothing, so the same link can open another after a failed one.
func TestEnrollLinkRegisterStart(t *testing.T) {
	if err := webauthnhelper.InitWebAuthn(&config.WebAuthnConfig{RPName: "Test", ChallengeTimeout: 60}); err != nil {
		t.Fatalf("InitWebAuthn: %v", err)
	}
	stubExporter(t, registerStub{session: true})

	rec := httptest.NewRecorder()
	passkeyhandler.CreateEnrollLink(rec, withSession(httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("enroll-link status = %d, want %d (body %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var link passkeyhandler.EnrollLinkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &link); err != nil {
		t.Fatalf("decode enroll-link: %v", err)
	}
	if link.Token == constants.EmptyString || link.ExpiresAt == constants.EmptyString {
		t.Fatalf("enroll-link body = %+v, want a token and an expiry", link)
	}
	expectSignedEntry(t, constants.RedisKeyPrefixEnrollToken+tokenDigest(link.Token), stubUserID)
	expectNoRawToken(t, link.Token)

	body := `{"enrollToken":"` + link.Token + `"}`
	for _, want := range []int{http.StatusOK, http.StatusOK} {
		rec := httptest.NewRecorder()
		passkeyhandler.RegisterStart(rec, jsonReq(body))
		if rec.Code != want {
			t.Fatalf("register/start with enroll token = %d, want %d (body %s)", rec.Code, want, rec.Body.String())
		}
	}
}

// The finish that saves a passkey spends the link before it writes anything, so a failed finish leaves
// it usable. A finish whose link is gone by then (spent by another ceremony, or expired) gets the
// refusal start gives and writes nothing. A ceremony opened before the upgrade holds an entry auth
// never signed: it saves nothing and leaves the link usable.
func TestEnrollLinkIsSpentByTheSavedPasskey(t *testing.T) {
	initWebAuthn(t)
	cases := []struct {
		name   string
		midway func(t *testing.T, token, challenge string)
		rpID   string
		status int // zero, here and in next: the link refusal
		saved  int
		next   int
	}{
		{"failed finish", nil, otherRPID, http.StatusUnauthorized, constants.DefaultInitValue, http.StatusOK},
		{"saved passkey", nil, webauthnHost, http.StatusCreated, constants.DefaultIncrementValue, constants.DefaultInitValue},
		{"spent by a second ceremony", func(t *testing.T, token, challenge string) {
			testutil.Equal(t, "second finish", finishWith(t, challengeOf(t, startWith(token)), webauthnHost).Code, http.StatusCreated)
			// As if the first finish read its challenge before the second start replaced it.
			if err := redisServer.Set(constants.RedisKeyPrefixChallenge+enrolledTargetID, testutil.ChallengeDigest(t, challenge)); err != nil {
				t.Fatalf("restore challenge: %v", err)
			}
		}, webauthnHost, constants.DefaultInitValue, constants.DefaultIncrementValue, constants.DefaultInitValue},
		{"expired mid-ceremony", func(_ *testing.T, token, _ string) {
			redisServer.SetTTL(constants.RedisKeyPrefixEnrollToken+tokenDigest(token), time.Second)
			redisServer.FastForward(2 * time.Second)
		}, webauthnHost, constants.DefaultInitValue, constants.DefaultInitValue, constants.DefaultInitValue},
		{"opened before the upgrade", func(t *testing.T, token, challenge string) {
			// A 0.1.2 pod stored the link's digest unsigned.
			key := constants.RedisKeyPrefixEnrolledCeremony + testutil.ChallengeDigest(t, challenge)
			if err := redisServer.Set(key, tokenDigest(token)); err != nil {
				t.Fatalf("older ceremony: %v", err)
			}
		}, webauthnHost, http.StatusBadRequest, constants.DefaultInitValue, http.StatusOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := inviteDirectory()
			testutil.StubBackend(t, fake)
			refusal := startWith(unknownToken)
			token, _, err := authhelper.CreateEnrollToken(enrolledTargetID)
			if err != nil {
				t.Fatalf("own link: %v", err)
			}
			challenge := challengeOf(t, startWith(token))
			if c.midway != nil {
				c.midway(t, token, challenge)
			}

			rec := finishWith(t, challenge, c.rpID)
			expectAnswer(t, "finish", rec, c.status, refusal)
			// On top of the passkey the account signed in with to create its link.
			testutil.Equal(t, "passkeys", fake.PasskeyCount(enrolledTargetID), constants.DefaultIncrementValue+c.saved)
			testutil.Equal(t, "identities", len(fake.User(enrolledTargetID).Identities), c.saved)
			expectAnswer(t, "next start", startWith(token), c.next, refusal)
		})
	}
}

// A zero status expects the link refusal itself: the same status and body, so the answers can't be told apart.
func expectAnswer(t *testing.T, step string, rec *httptest.ResponseRecorder, status int, refusal *httptest.ResponseRecorder) {
	t.Helper()
	if status != constants.DefaultInitValue {
		testutil.Equal(t, step, rec.Code, status)
		return
	}
	testutil.Equal(t, step+" status", rec.Code, refusal.Code)
	testutil.Equal(t, step+" answer", rec.Body.String(), refusal.Body.String())
}

// Redis is untrusted, so a link is stored under the digest of its token, never the token.
func tokenDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

const (
	// The account registerStub serves and its session names.
	stubUserID      = "uid"
	unreadableEntry = "not json"
	brokenToken     = "broken-token"
	hashField       = "f"
)

// A finish names its user by the session, or else by the signed ceremony: a pending self-registration,
// an account opened with a link, or one with no passkey yet. A lookup that can't answer fails the finish,
// and an account that holds a passkey gets no other one without a session or a link.
func TestGetUserForRegistrationNamesTheCaller(t *testing.T) {
	cases := []struct {
		name    string
		stub    registerStub
		pending string
		signed  bool
		digest  string
		want    string
		refusal string
	}{
		{name: "session", stub: registerStub{session: true}, want: stubUserID},
		{name: "session, account unreadable", stub: registerStub{session: true, userDown: true}},
		{name: "pending entry unreadable", pending: unreadableEntry, signed: true},
		{name: "pending entry auth never signed", pending: unreadableEntry, refusal: string(constants.ErrChallengeNotFound)},
		{name: "account unreadable", stub: registerStub{userDown: true}},
		{name: "account with a passkey", refusal: string(constants.ErrUserAlreadyHasPasskeys)},
		{name: "account opened with a link", digest: hashField, want: stubUserID},
		{name: "account without a passkey", stub: registerStub{noPasskeys: true}, want: stubUserID},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stubExporter(t, c.stub)
			if c.pending != constants.EmptyString {
				parkPendingUser(t, c.pending, c.signed)
			}
			r := jsonReq(emptyJSON)
			if c.stub.session {
				r = withSession(r)
			}
			ceremony := func(*http.Request) (string, string, error) { return stubUserID, c.digest, nil }
			_, userID, _, err := authhelper.GetUserForRegistration(r, ceremony)
			expectRegistrationUser(t, userID, err, c.want, c.refusal)
		})
	}
}

func parkPendingUser(t *testing.T, pending string, signed bool) {
	t.Helper()
	key := constants.RedisKeyPrefixPendingUser + stubUserID
	if signed {
		pending = signedEntry(t, key, pending)
	}
	if err := redisServer.Set(key, pending); err != nil {
		t.Fatalf("park pending user: %v", err)
	}
	t.Cleanup(func() { redisServer.Del(constants.RedisKeyPrefixPendingUser + stubUserID) })
}

func expectRegistrationUser(t *testing.T, userID string, err error, want, refusal string) {
	t.Helper()
	if (err == nil) != (want != constants.EmptyString) || userID != want {
		t.Fatalf("GetUserForRegistration = (%q, %v), want %q", userID, err, want)
	}
	if refusal != constants.EmptyString {
		testutil.Equal(t, "refusal", err.Error(), refusal)
	}
}

// A link store or account lookup that can't answer fails the request: the link is neither honored
// nor reported dead (the 401 every dead link gets), and a finish that can't spend its link saves nothing.
func TestEnrollLinkLookupFaultsFailTheRequest(t *testing.T) {
	initWebAuthn(t)
	fake := inviteDirectory()
	testutil.StubBackend(t, fake)

	// Opening, the link's entry holds another type.
	brokenKey := constants.RedisKeyPrefixEnrollToken + tokenDigest(brokenToken)
	redisServer.HSet(brokenKey, hashField, unreadableEntry)
	t.Cleanup(func() { redisServer.Del(brokenKey) })
	testutil.Equal(t, "start, link unreadable", startWith(brokenToken).Code, http.StatusBadRequest)

	token, _, err := authhelper.CreateEnrollToken(enrolledTargetID)
	if err != nil {
		t.Fatalf("own link: %v", err)
	}
	fake.SetDown(true)
	testutil.Equal(t, "start, account unreadable", startWith(token).Code, http.StatusServiceUnavailable)
	fake.SetDown(false)

	// Finishing, the link's entry turned into another type mid-ceremony.
	challenge := challengeOf(t, startWith(token))
	key := constants.RedisKeyPrefixEnrollToken + tokenDigest(token)
	redisServer.Del(key)
	redisServer.HSet(key, hashField, unreadableEntry)
	t.Cleanup(func() { redisServer.Del(key) })
	testutil.Equal(t, "finish, link unreadable", finishWith(t, challenge, webauthnHost).Code, http.StatusBadRequest)
	testutil.Equal(t, "passkeys", fake.PasskeyCount(enrolledTargetID), constants.DefaultIncrementValue)
}

// The fake exporter turns away an identities patch that doesn't decode, as the exporter does, so no
// test passes on a body the real one would refuse.
func TestFakeExporterRefusesMalformedIdentities(t *testing.T) {
	fake := inviteDirectory()
	rec := httptest.NewRecorder()
	fake.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/v1/users/"+enrolledTargetID,
		strings.NewReader(`{"identities":"`+unreadableEntry+`"}`)))
	testutil.Equal(t, "status", rec.Code, http.StatusBadRequest)
	testutil.Equal(t, "identities", len(fake.User(enrolledTargetID).Identities), constants.DefaultInitValue)
}

// No link is minted for a frozen account (409), and nothing is stored unsigned: without the service token no link or
// invite is written and no self-registration starts (500, a server fault).
func TestLinksNeedASignatureAndAThawedAccount(t *testing.T) {
	initWebAuthn(t)
	unsigned := func(t *testing.T) { t.Setenv(dataconstants.EnvAuthSigningKey, constants.EmptyString) }
	linkFor := func(stub registerStub) func(t *testing.T) int {
		return func(t *testing.T) int {
			stubExporter(t, stub)
			rec := httptest.NewRecorder()
			passkeyhandler.CreateEnrollLink(rec, withSession(httptest.NewRequestWithContext(t.Context(), http.MethodPost, testPath, nil)))
			return rec.Code
		}
	}
	sessionLink := linkFor(registerStub{session: true})
	invite := func(t *testing.T) int {
		testutil.StubBackend(t, inviteDirectory())
		rec := httptest.NewRecorder()
		routed(rec, enrollLinkReq(http.MethodPost, plainTargetID, usersOwner()))
		return rec.Code
	}
	selfRegistration := func(t *testing.T) int {
		stubExporter(t, &proofStub{})
		awaitSelfRegistration(t, true)
		return startSelfRegistration().Code
	}
	cases := []struct {
		name string
		prep func(t *testing.T)
		run  func(t *testing.T) int
		want int
	}{
		{"session link, account frozen", func(*testing.T) {}, linkFor(registerStub{session: true, frozen: true}), http.StatusConflict},
		{"session link, no service token", unsigned, sessionLink, http.StatusInternalServerError},
		{"invite, no service token", unsigned, invite, http.StatusInternalServerError},
		{"self-registration, no service token", unsigned, selfRegistration, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.prep(t)
			testutil.Equal(t, "status", c.run(t), c.want)
		})
	}
}

// A passkey whose identity the exporter fails to attach is not saved (500).
func TestNoPasskeyWithoutItsIdentity(t *testing.T) {
	initWebAuthn(t)
	fake := inviteDirectory()
	testutil.StubBackend(t, &failingRoute{inner: fake, method: http.MethodPatch, suffix: "/" + plainTargetID})
	token, _, err := authhelper.CreateEnrollToken(plainTargetID)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "finish", finishWith(t, challengeOf(t, startWith(token)), webauthnHost).Code, http.StatusInternalServerError)
	testutil.Equal(t, "saved passkeys", fake.PasskeyCount(plainTargetID), constants.DefaultInitValue)
}
