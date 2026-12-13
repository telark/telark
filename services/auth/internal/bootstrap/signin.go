package bootstrap

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	authdata "github.com/telark/telark/internal/data/auth"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
)

// The bootstrap account's sign-in signs for the session it opens: the session is made before the ceremony and waits
// in a cookie, and the challenge binds its name and its times, which the exporter derives and checks again.
func BeginSignIn(w http.ResponseWriter) (webauthn.LoginOption, error) {
	session, _, err := authhelper.NewSession()
	if err != nil {
		return nil, err
	}
	authhelper.SetSignInCookie(w, strings.Join(
		[]string{session.SessionToken, session.CreatedTimestamp, session.ExpiresTimestamp}, constants.DotSeparator))
	return webauthn.WithChallenge(authdata.ChallengeFor(signInBinding(session))), nil
}

func signInBinding(session *authdata.Session) [sha256.Size]byte {
	return authdata.BindingOf(authdata.SessionName(session.SessionToken), eps.ActionSignIn,
		session.CreatedTimestamp, session.ExpiresTimestamp)
}

// The session the sign-in's cookie holds, with the assertion as its proof, when the challenge the authenticator signed
// binds it: a swapped or edited cookie names another session than the one signed for, and opens none.
func SignedSession(r *http.Request, challenge string, body []byte) (*authdata.Session, time.Time, error) {
	session, expiresAt, err := heldSession(r)
	if err != nil || !authdata.Bound(challenge, signInBinding(session)) {
		return nil, time.Time{}, errors.New(string(constants.ErrChallengeNotFound))
	}
	// The body verified as an assertion a moment ago, so it decodes, and only its assertion is kept: neither can fail.
	var assertion protocol.CredentialAssertionResponse
	_ = json.Unmarshal(body, &assertion)
	proof, _ := json.Marshal(assertion)
	session.Proof = string(proof)
	return session, expiresAt, nil
}

// The token and the two times, none of which holds the separator, as the browser kept them: it could have edited
// them, and a value cut short ends in a time that doesn't parse.
func heldSession(r *http.Request) (*authdata.Session, time.Time, error) {
	cookie, err := r.Cookie(xauthz.CookieName(constants.CookieSignIn))
	if err != nil {
		return nil, time.Time{}, err
	}
	token, times, _ := strings.Cut(cookie.Value, constants.DotSeparator)
	created, expires, _ := strings.Cut(times, constants.DotSeparator)
	expiresAt, err := time.Parse(constants.TimeFormatRFC3339, expires)
	return &authdata.Session{SessionToken: token, CreatedTimestamp: created, ExpiresTimestamp: expires}, expiresAt, err
}
