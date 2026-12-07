package auth

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	dataerrors "github.com/telark/telark/internal/data/errors"
	userresource "github.com/telark/telark/internal/data/resources/user"
	"github.com/telark/telark/internal/data/text"
	restshared "github.com/telark/telark/internal/rest/clients/shared"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/auth/internal/clients"
	"github.com/telark/telark/services/auth/internal/constants"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
)

func ValidateSession(sessionToken string) (string, error) {
	if sessionToken == constants.EmptyString {
		return constants.EmptyString, errors.New(string(constants.ErrMissingSessionToken))
	}

	client := clients.GetSessionClient()
	session, err := client.GetSessionByToken(sessionToken)
	if err != nil {
		if errors.Is(err, restshared.ErrNotFound) {
			return constants.EmptyString, errors.New(string(constants.ErrSessionNotFound))
		}
		if errors.Is(err, restshared.ErrGone) {
			return constants.EmptyString, errors.New(string(constants.ErrSessionExpired))
		}
		lg.Warn(fmt.Sprintf(string(constants.ErrFailedGetSession), err))
		return constants.EmptyString, shared.ErrBackendUnavailable
	}

	if session == nil {
		return constants.EmptyString, errors.New(string(constants.ErrSessionNotFound))
	}

	expiresAt, err := time.Parse(constants.TimeFormatRFC3339, session.ExpiresTimestamp)
	if err != nil || time.Now().After(expiresAt) {
		return constants.EmptyString, errors.New(string(constants.ErrSessionExpired))
	}

	return session.UserID, nil
}

func ExtractSessionToken(r *http.Request) (string, error) {
	token := r.Header.Get(constants.HeaderSessionToken)
	if token == constants.EmptyString {
		return constants.EmptyString, errors.New(string(constants.ErrMissingSessionToken))
	}
	return token, nil
}

func ExtractCredentialID(r *http.Request) (string, error) {
	credID, err := shared.GetPathParam(r, constants.CredentialIDPathParam)
	if err != nil || credID == constants.EmptyString {
		return constants.EmptyString, errors.New(string(constants.ErrMissingCredentialID))
	}
	return credID, nil
}

func ValidateSessionFromRequest(r *http.Request) (string, error) {
	sessionToken, err := ExtractSessionToken(r)
	if err != nil {
		return constants.EmptyString, err
	}
	return ValidateSession(sessionToken)
}

func ValidateSessionAndExtractCredentialID(r *http.Request) (userID string, credentialID string, err error) {
	userID, err = ValidateSessionFromRequest(r)
	if err != nil {
		return constants.EmptyString, constants.EmptyString, err
	}
	credentialID, err = ExtractCredentialID(r)
	if err != nil {
		return constants.EmptyString, constants.EmptyString, err
	}
	return userID, credentialID, nil
}

// No phase: the exporter keeps the stored one, so a stamp can never undo a
// suspension or activation an admin made while the login was in flight.
func UpdateUserLastLogin(userID string) {
	userClient := clients.GetUserClient()
	updateData := map[string]any{
		constants.UserFieldStatus: map[string]any{
			constants.UserStatusFieldLastLoginAt: time.Now().UTC().Format(constants.TimeFormatRFC3339),
		},
	}
	resp := userClient.PatchUserByID(userID, updateData)
	if resp.Status >= constants.HTTPBadRequest {
		lg.Error(fmt.Sprintf(string(constants.ErrFailedUpdateLastLogin), shared.IdentityHash(userID), resp.Status, resp.Message))
	}
}

// The browser fills these, so an oversized value is cut rather than failing the sign-in.
func truncateMetadata(meta authdata.DeviceMetadata) authdata.DeviceMetadata {
	for _, field := range []**string{&meta.Browser, &meta.Device, &meta.OS, &meta.Location, &meta.UserAgent} {
		if *field != nil {
			cut := text.Truncate(**field, constants.DeviceMetadataMaxLen)
			*field = &cut
		}
	}
	return meta
}

// A session that begins now, before any account owns it: its token and its times.
func NewSession() (session *authdata.Session, expiresAt time.Time, err error) {
	cfg, err := shared.GetCachedConfig()
	if err != nil {
		return nil, time.Time{}, err
	}
	sessionToken, err := shared.GenerateSessionToken()
	if err != nil {
		return nil, time.Time{}, fmt.Errorf(string(constants.ErrFailedGenerateSessionToken), err)
	}
	createdAt := time.Now().UTC()
	expiresAt = createdAt.Add(time.Duration(cfg.WebAuthn.SessionExpiry) * time.Hour)
	return &authdata.Session{
		SessionToken:     sessionToken,
		CreatedTimestamp: createdAt.Format(constants.TimeFormatRFC3339),
		ExpiresTimestamp: expiresAt.Format(constants.TimeFormatRFC3339),
	}, expiresAt, nil
}

func CreateUserSession(
	userID string, meta *authdata.DeviceMetadata, stamp authdata.Stamp,
) (token string, expiresAt time.Time, err error) {
	session, expiresAt, err := NewSession()
	if err == nil {
		err = OpenSession(session, userID, meta, stamp)
	}
	if err != nil {
		return constants.EmptyString, time.Time{}, err
	}
	return session.SessionToken, expiresAt, nil
}

// Every login path ends here, so this is where a terminating (410) or
// non-active account is refused a session. stamp is the sign-in ceremony's, which the exporter fences the write with.
func OpenSession(session *authdata.Session, userID string, meta *authdata.DeviceMetadata, stamp authdata.Stamp) error {
	user, err := GetUserByIDWithErrorHandling(userID)
	if err != nil {
		return err
	}
	phase := userresource.AccountPhase(user.Status.Phase)
	// Callers get here only with a verified credential, so naming the suspension leaks nothing.
	if phase == userresource.AccountPhaseSuspended {
		return shared.Refuse(constants.RefusalAccountSuspended, errors.New(string(constants.ErrUserSuspended)))
	}
	if phase != userresource.AccountPhaseActive {
		return shared.Refuse(constants.RefusalAccountNotActive, errors.New(string(dataerrors.ErrAuthzUserNotActive)))
	}

	session.UserID = userID
	if meta != nil {
		session.DeviceMetadata = truncateMetadata(*meta)
	}

	// Checked again right before the write, so a frozen account gets its own answer. The exporter refuses the session
	// of a sign-in that began before an auth request froze the account whenever it lands.
	if err := RefuseFrozen(userID, constants.EmptyString); err != nil {
		return err
	}
	resp := clients.GetSessionClient().CreateSessionByUser(userID, session, stamp)
	if resp.Status >= constants.HTTPBadRequest {
		return sessionRefused(userID, resp.Status, shared.ExporterMessage(resp.Message))
	}
	return nil
}

// The exporter's refusal of a bootstrap session that no anchored passkey proves is named to the person signing in,
// matched on its exact text, since the assertion already verified against the account's passkeys. Any other refusal,
// a capability or service identity 403 included, stays a fault.
func sessionRefused(userID string, status int, message string) error {
	if status == http.StatusForbidden && message == string(authdata.ErrSessionUnproven) {
		lg.Warn(fmt.Sprintf(string(constants.WarnBootstrapSessionRefused), shared.IdentityHash(userID), message))
		return shared.Refuse(constants.RefusalBootstrapSessionUnproven, errors.New(string(constants.ErrBootstrapSessionUnproven)))
	}
	return fmt.Errorf(string(constants.ErrFailedCreateSession), message)
}

// The session leaves auth only in this cookie: HttpOnly, so no script reads it, Strict and host-only, and Secure,
// since auth can't tell the browser's scheme behind nginx (browsers but Safari keep it on http://localhost). It
// ends with the session, and is __Host- prefixed when every passkey origin is https (xauthz.SessionCookieName).
func SetSessionCookie(w http.ResponseWriter, token string, expiresAt time.Time) {
	http.SetCookie(w, cookie(xauthz.SessionCookieName(), token, max(int(time.Until(expiresAt).Seconds()), constants.DefaultIncrementValue)))
}

func ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, cookie(xauthz.SessionCookieName(), constants.EmptyString, constants.CookieMaxAgeDelete))
}

// The bootstrap account's sign-in keeps the session made for it here from its start to its finish, under the session
// cookie's rules and for as long as the challenge lives. Redis never holds it: a reader there would own the session.
func SetSignInCookie(w http.ResponseWriter, value string) {
	http.SetCookie(w, cookie(xauthz.CookieName(constants.CookieSignIn), value, constants.RedisTTLChallenge))
}

func ClearSignInCookie(w http.ResponseWriter) {
	http.SetCookie(w, cookie(xauthz.CookieName(constants.CookieSignIn), constants.EmptyString, constants.CookieMaxAgeDelete))
}

func cookie(name, value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     constants.CookiePath,
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}
