package auth

import "github.com/telark/telark/internal/api/base"

const (
	internalPasskeyByCredentialID base.Endpoint = "internal/auth/passkeys/{credentialId}"
	passkeyByCredentialID         base.Endpoint = "auth/passkeys/{credentialId}"
	selfSession                   base.Endpoint = "auth/sessions/self"

	StartLogin    base.Endpoint = "auth/login/start"
	FinishLogin   base.Endpoint = "auth/login/finish"
	StartRegister base.Endpoint = "auth/register/start"
	Logout        base.Endpoint = "auth/logout"

	// Single-admin mode only. Auth and the exporter both serve the password change; the exporter's routes are Internal.
	LoginPassword       base.Endpoint = "auth/login/password"
	CreateAdminSession  base.Endpoint = "auth/admin/sessions"
	ChangeAdminPassword base.Endpoint = "auth/admin/password"

	// Public bootstrap config (no authentication).
	Config base.Endpoint = "auth/config"

	// Served by the exporter only.
	CreateInternalPasskeyByUser                base.Endpoint = "internal/auth/passkeys"
	GetAllInternalPasskeysByUser               base.Endpoint = "internal/auth/passkeys"
	GetInternalPasskeyByUserAndCredentialID    base.Endpoint = internalPasskeyByCredentialID
	PatchInternalPasskeyByUserAndCredentialID  base.Endpoint = internalPasskeyByCredentialID
	DeleteInternalPasskeyByUserAndCredentialID base.Endpoint = internalPasskeyByCredentialID

	// Served by the exporter only: the AuthRequest objects auth runs, and the status of each.
	GetPendingAuthRequests base.Endpoint = "internal/auth/requests/pending"
	PatchAuthRequestStatus base.Endpoint = "internal/auth/requests/{id}/status"

	// Served by the auth service, proxying the internal passkey endpoints above.
	GetAllPasskeysByUserViaProxy               base.Endpoint = "auth/passkeys"
	CreatePasskeyByUserViaProxy                base.Endpoint = "auth/passkeys"
	GetPasskeyByUserAndCredentialIDViaProxy    base.Endpoint = passkeyByCredentialID
	PatchPasskeyByUserAndCredentialIDViaProxy  base.Endpoint = passkeyByCredentialID
	DeletePasskeyByUserAndCredentialIDViaProxy base.Endpoint = passkeyByCredentialID
	CreatePasskeyEnrollLink                    base.Endpoint = "auth/passkeys/enroll-link"

	// The self session is the one the X-Session-Token header names; the token never enters a path.
	CreateSessionByUser  base.Endpoint = "internal/auth/users/{userId}/sessions"
	GetAllSessionsByUser base.Endpoint = "auth/sessions"
	GetSelfSession       base.Endpoint = selfSession
	DeleteSelfSession    base.Endpoint = selfSession
	PatchSelfSession     base.Endpoint = selfSession
	// Another session of the caller's own account, addressed by its session-<sha256> name.
	DeleteSessionByName base.Endpoint = "auth/sessions/{name}"

	GetMyPermissions base.Endpoint = "auth/permissions"

	OIDCGoogleCallback base.Endpoint = "auth/oidc/google/callback"
	OIDCGoogleNonce    base.Endpoint = "auth/oidc/google/nonce"
	OIDCConfig         base.Endpoint = "auth/oidc/config"
	SelfRegistration   base.Endpoint = "auth/self-registration"
	AuthAlerts         base.Endpoint = "auth/alerts"
	UserEnrollLink     base.Endpoint = "auth/users/{id}/enroll-link"

	// Async business delete; the finalizer-backed cleanup runs afterwards.
	DeleteUserCleanup       base.Endpoint = "auth/users/{id}"
	DeleteGroupCleanup      base.Endpoint = "auth/groups/{id}"
	DeleteAccessRoleCleanup base.Endpoint = "auth/accessroles/{id}"

	QuerySessionUser = "user"
)
