package handlers

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/services/auth/internal/constants"
	authhandler "github.com/telark/telark/services/auth/internal/handlers/auth"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	signInCookieName = "telark_signin"
	ceremonySeconds  = 60
	responseField    = "response"
	heldSeparator    = "."
	heldParts        = 3
	heldToken        = 0
	heldStart        = 1
	heldEnd          = 2
	sessionsSuffix   = "/sessions"
)

// The chart's SESSION_COOKIE_HOST_PREFIX value and the name the sign-in cookie then goes by.
var signInCookieNames = map[string]string{
	"false": signInCookieName,
	"true":  dataconstants.CookieSessionHostPrefix + signInCookieName,
}

func cookieNamed(t *testing.T, cookies []*http.Cookie, name string) *http.Cookie {
	t.Helper()
	at := slices.IndexFunc(cookies, func(c *http.Cookie) bool { return c.Name == name })
	if at < constants.DefaultInitValue {
		t.Fatalf("cookies = %+v, want one named %s", cookies, name)
	}
	return cookies[at]
}

// The session a sign-in cookie holds: its token, its start and its end, dot-separated.
func sessionHeldIn(t *testing.T, cookie *http.Cookie) authdata.Session {
	t.Helper()
	held := strings.Split(cookie.Value, heldSeparator)
	if len(held) != heldParts {
		t.Fatalf("sign-in cookie %q holds no session", cookie.Value)
	}
	return authdata.Session{SessionToken: held[heldToken], CreatedTimestamp: held[heldStart], ExpiresTimestamp: held[heldEnd]}
}

// A cookie as a browser sends it back: only its name and value travel.
func sent(name string, held ...string) *http.Cookie {
	return &http.Cookie{Name: name, Value: strings.Join(held, heldSeparator), Secure: true, HttpOnly: true,
		SameSite: http.SameSiteStrictMode}
}

func bindingOfSession(held authdata.Session) [sha256.Size]byte {
	return authdata.BindingOf(authdata.SessionName(held.SessionToken), bootstrapeps.ActionSignIn,
		held.CreatedTimestamp, held.ExpiresTimestamp)
}

func decoded(t *testing.T, raw string) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		t.Fatalf("%q is no JSON object: %v", raw, err)
	}
	return value
}

// The bootstrap account signs for the session its sign-in opens. The start makes the session and keeps it in a
// ceremony cookie, never in Redis, and binds it into the challenge; the finish sends the exporter that very session
// with the assertion alone as its proof, sets it as the session cookie and ends the ceremony cookie.
func TestBootstrapSignInSignsForItsSession(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	for hostPrefix, name := range signInCookieNames {
		t.Run(name, func(t *testing.T) {
			t.Setenv(dataconstants.EnvSessionCookieHostPrefix, hostPrefix)
			priv := testutil.NewP256Key(t)
			fake := pinnedDirectory(t, priv, telarkconfig.BootstrapStateCompleted)
			testutil.StubBackend(t, fake)

			started := signInChallenge(t)
			cookie := cookieNamed(t, started.cookies, name)
			if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" ||
				cookie.Domain != constants.EmptyString || cookie.MaxAge != ceremonySeconds {
				t.Fatalf("cookie = %+v, want HttpOnly, Secure, Strict, Path=/, no Domain, Max-Age %d", cookie, ceremonySeconds)
			}
			held := sessionHeldIn(t, cookie)
			testutil.Equal(t, "challenge bound to the held session", authdata.Bound(started.challenge, bindingOfSession(held)), true)
			testutil.Equal(t, "token in Redis", strings.Contains(redisServer.Dump(), held.SessionToken), false)

			body := assertionBody(t, priv, flagVerified, started.challenge, map[string]any{"email": bootstrapEmail})
			rec := httptest.NewRecorder()
			authhandler.LoginFinish(rec, started.finish(body))
			testutil.Equal(t, "login", rec.Code, http.StatusOK)

			sessions := fake.Sessions()
			testutil.Equal(t, "sessions", len(sessions), constants.DefaultIncrementValue)
			opened := sessions[constants.DefaultInitValue]
			testutil.Equal(t, "token", opened.SessionToken, held.SessionToken)
			testutil.Equal(t, "start", opened.CreatedTimestamp, held.CreatedTimestamp)
			testutil.Equal(t, "end", opened.ExpiresTimestamp, held.ExpiresTimestamp)
			proof, err := protocol.ParseCredentialRequestResponseBytes([]byte(opened.Proof))
			if err != nil {
				t.Fatalf("proof %q is no assertion: %v", opened.Proof, err)
			}
			signed := proof.Response.CollectedClientData.Challenge
			testutil.Equal(t, "proof bound to the session", authdata.Bound(signed, bindingOfSession(opened)), true)
			testutil.Equal(t, "what was signed", marshal(t, decoded(t, opened.Proof)[responseField]), marshal(t, decoded(t, body)[responseField]))
			testutil.Equal(t, "email in the proof", strings.Contains(opened.Proof, bootstrapEmail), false)

			answered := rec.Result().Cookies()
			testutil.Equal(t, "session cookie", cookieNamed(t, answered, cookieNames[hostPrefix]).Value, held.SessionToken)
			testutil.Equal(t, "sign-in cookie ended", cookieNamed(t, answered, name).MaxAge < constants.DefaultInitValue, true)
		})
	}
}

func marshal(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The finish opens only the session its assertion signed for: without the start's cookie, with another sign-in's, or
// with one edited since, it is refused and the exporter is sent no session.
func TestBootstrapSignInOpensNoOtherSession(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	edited := func(change func(*authdata.Session)) func(*testing.T, []*http.Cookie) []*http.Cookie {
		return func(t *testing.T, cookies []*http.Cookie) []*http.Cookie {
			held := sessionHeldIn(t, cookieNamed(t, cookies, signInCookieName))
			change(&held)
			return []*http.Cookie{sent(signInCookieName, held.SessionToken, held.CreatedTimestamp, held.ExpiresTimestamp)}
		}
	}
	cases := map[string]func(*testing.T, []*http.Cookie) []*http.Cookie{
		"no cookie":                func(*testing.T, []*http.Cookie) []*http.Cookie { return nil },
		"another sign-in's cookie": func(t *testing.T, _ []*http.Cookie) []*http.Cookie { return signInChallenge(t).cookies },
		"a cookie cut short": func(t *testing.T, cookies []*http.Cookie) []*http.Cookie {
			held := sessionHeldIn(t, cookieNamed(t, cookies, signInCookieName))
			return []*http.Cookie{sent(signInCookieName, held.SessionToken, held.CreatedTimestamp)}
		},
		"another token": edited(func(held *authdata.Session) { held.SessionToken = "another-token" }),
		"another start": edited(func(held *authdata.Session) {
			held.CreatedTimestamp = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
		}),
		"a later end": edited(func(held *authdata.Session) {
			held.ExpiresTimestamp = time.Now().UTC().Add(sessionHours * time.Hour * sessionHours).Format(time.RFC3339)
		}),
		"an end that is no time": edited(func(held *authdata.Session) { held.ExpiresTimestamp = "never" }),
	}
	for name, kept := range cases {
		t.Run(name, func(t *testing.T) {
			priv := testutil.NewP256Key(t)
			fake := pinnedDirectory(t, priv, telarkconfig.BootstrapStateCompleted)
			testutil.StubBackend(t, fake)
			started := signInChallenge(t)
			body := assertionBody(t, priv, flagVerified, started.challenge, map[string]any{"email": bootstrapEmail})
			rec := httptest.NewRecorder()
			authhandler.LoginFinish(rec, startedSignIn{cookies: kept(t, started.cookies)}.finish(body))
			testutil.Equal(t, "login", rec.Code, http.StatusUnauthorized)
			testutil.Equal(t, "sessions", fake.SessionsIssued(), constants.DefaultInitValue)
			testutil.Equal(t, "session cookie set", slices.ContainsFunc(rec.Result().Cookies(), func(c *http.Cookie) bool {
				return c.Name == dataconstants.CookieSession
			}), false)
		})
	}
}

// When the exporter refuses the bootstrap account's session as unproven, the finish answers that refusal with its
// status, its text and its code, and sets no session cookie. Any other 403 of the create stays a fault.
func TestUnprovenBootstrapSessionIsNamed(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	cases := []struct {
		name, message, code string
		want                int
	}{
		{"the proof refusal", string(authdata.ErrSessionUnproven), constants.RefusalBootstrapSessionUnproven, http.StatusForbidden},
		{"another 403", "the caller may not create sessions", constants.EmptyString, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			priv := testutil.NewP256Key(t)
			fake := pinnedDirectory(t, priv, telarkconfig.BootstrapStateCompleted)
			testutil.StubBackend(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, sessionsSuffix) {
					fake.ServeHTTP(w, r)
					return
				}
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(marshal(t, map[string]any{"error": true, "message": c.message})))
			}))
			started := signInChallenge(t)
			body := assertionBody(t, priv, flagVerified, started.challenge, map[string]any{"email": bootstrapEmail})
			rec := httptest.NewRecorder()
			authhandler.LoginFinish(rec, started.finish(body))
			testutil.Equal(t, "login", rec.Code, c.want)
			answer := decoded(t, rec.Body.String())
			if c.code != constants.EmptyString {
				testutil.Equal(t, "message", answer["message"], any(string(constants.ErrBootstrapSessionUnproven)))
				testutil.Equal(t, "code", answer["code"], any(c.code))
			}
			testutil.Equal(t, "session cookie set", slices.ContainsFunc(rec.Result().Cookies(), func(cookie *http.Cookie) bool {
				return cookie.Name == dataconstants.CookieSession && cookie.MaxAge > constants.DefaultInitValue
			}), false)
		})
	}
}

// Any other account's sign-in is as before: no ceremony cookie, a session made at the finish, and no proof.
func TestOtherAccountsSignInWithoutProof(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	priv := testutil.NewP256Key(t)
	fake := pinnedDirectory(t, priv, telarkconfig.BootstrapStateCompleted)
	memberWithPasskey(fake)
	testutil.StubBackend(t, fake)
	started := challengeFor(t, memberEmail)
	testutil.Equal(t, "cookies at the start", len(started.cookies), constants.DefaultInitValue)
	rec := httptest.NewRecorder()
	authhandler.LoginFinish(rec, started.finish(assertionBody(t, priv, flagVerified, started.challenge, map[string]any{"email": memberEmail})))
	testutil.Equal(t, "login", rec.Code, http.StatusOK)
	sessions := fake.Sessions()
	testutil.Equal(t, "sessions", len(sessions), constants.DefaultIncrementValue)
	testutil.Equal(t, "proof", sessions[constants.DefaultInitValue].Proof, constants.EmptyString)
	expectSessionCookie(t, rec, dataconstants.CookieSession)
}

// The pinned account's passkey, moved to an account without the bootstrap marker.
func memberWithPasskey(fake *testutil.FakeExporter) {
	fake.Users[plainTargetID].Email = memberEmail
	key := fake.Credentials[bootstrapID][constants.DefaultInitValue]
	key.UserID = plainTargetID
	fake.Credentials[plainTargetID] = []authdata.Passkey{key}
}
