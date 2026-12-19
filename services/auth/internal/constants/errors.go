package constants

import "github.com/telark/telark/internal/api/errors"

const (
	// General Errors.
	ErrInternalServerError errors.Error = "internal server error"

	// Authentication Errors.
	ErrInvalidEmail            errors.Error = "invalid email"
	ErrUserNotFound            errors.Error = "user not found"
	ErrUserSuspended           errors.Error = "user account is suspended"
	ErrUserAlreadyHasPasskeys  errors.Error = "user already has passkeys. please login first"
	ErrRegisterEmailMismatch   errors.Error = "email does not belong to the signed-in user"
	ErrEnrollTokenInvalid      errors.Error = "invalid or expired enrollment token"
	ErrRegistrationNeedsProof  errors.Error = "account already exists. sign in or use an enrollment link to add a passkey"
	ErrReservedEmail           errors.Error = "this email is reserved for an administrator. ask the operator to enroll it"
	ErrSignInSettingsBootstrap errors.Error = "only the bootstrap administrator can change how people sign in"
	ErrNoPasskeysFound         errors.Error = "no passkeys found for user"
	ErrChallengeNotFound       errors.Error = "challenge not found"
	ErrSessionNotFound         errors.Error = "session not found"
	ErrSessionExpired          errors.Error = "session has expired"
	ErrMissingSessionToken     errors.Error = "missing session token"
	ErrPasskeyNotFound         errors.Error = "passkey not found"
	ErrTooManyAttempts         errors.Error = "too many attempts right now: wait a minute, then try again"

	// WebAuthn Errors.
	ErrWebAuthnSetupFailed          errors.Error = "failed to setup WebAuthn %v"
	ErrChallengeGenerationFailed    errors.Error = "failed to generate challenge %v"
	ErrCredentialVerificationFailed errors.Error = "credential verification failed %v"
	ErrOriginNotAllowed             errors.Error = "origin not allowed for relying party"

	// Client Errors.
	ErrFailedGetUser          errors.Error = "failed to get user identityHash=%s: %v"
	ErrFailedCreateUser       errors.Error = "failed to create user identityHash=%s: status %d: %s"
	ErrFailedDiscardUser      errors.Error = "failed to delete unfinished self-registration identityHash=%s"
	ErrFailedRoleRepair       errors.Error = "failed to repair missing role for identityHash=%s: status %d"
	ErrFailedAttachIdentity   errors.Error = "failed to attach identity to identityHash=%s: status %d"
	ErrFailedDetachIdentity   errors.Error = "failed to detach passkey identity from identityHash=%s: %v"
	ErrFailedGetPasskeys      errors.Error = "failed to get passkeys: %s"
	ErrFailedCreateChallenge  errors.Error = "failed to create challenge: %s"
	ErrFailedGetChallenge     errors.Error = "failed to get challenge: %s"
	ErrFailedDeleteChallenge  errors.Error = "failed to delete challenge: %s"
	ErrFailedStoreEnrollToken errors.Error = "failed to store enrollment token: %s"
	ErrFailedGetEnrollToken   errors.Error = "failed to get enrollment token: %s"
	ErrFailedRevokeInvite     errors.Error = "failed to revoke enrollment link: %s"
	ErrFailedSetInvite        errors.Error = "failed to record the enrollment invite of identityHash=%s: status %d"
	ErrFailedStorePendingUser errors.Error = "failed to store pending registration: %s"
	ErrFailedGetPendingUser   errors.Error = "failed to get pending registration: %s"
	ErrFailedCreateSession    errors.Error = "failed to create session: %s"
	ErrFailedGetSession       errors.Error = "failed to get session: %s"
	ErrFailedDeleteSession    errors.Error = "failed to delete session: %s"
	ErrFailedUpdatePasskey    errors.Error = "failed to update passkey: %s"
	ErrFailedUpdateLastLogin  errors.Error = "failed to update last login for identityHash=%s: status %d: %s"
	ErrFailedProxyRequest     errors.Error = "failed to proxy request: %s"
	ErrFailedLoadGroup        errors.Error = "failed to load group %s: %v"
	ErrFailedLoadRole         errors.Error = "failed to load role %s: %v"

	// Encoding/Decoding Errors.
	ErrFailedDecodeRequest       errors.Error = "failed to decode request body: %s"
	ErrPasswordLoginFailed       errors.Error = "invalid password"
	ErrPasswordBodyInvalid       errors.Error = "invalid request body"
	ErrAdminPasswordChange       errors.Error = "failed to change the admin password: %s"
	ErrFailedParseRequestBody    errors.Error = "failed to parse request body: %s"
	ErrFailedEncodeResponse      errors.Error = "failed to encode response: %s"
	ErrFailedReadRequestBody     errors.Error = "failed to read request body: %s"
	ErrFailedDecodePublicKey     errors.Error = "failed to decode public key: %v"
	ErrFailedCloseRequestBody    errors.Error = "failed to close request body: %v"
	ErrFailedGenerateRandomBytes errors.Error = "failed to generate random bytes: %v"
	ErrWebAuthnNotInitialized    errors.Error = "WebAuthn not initialized"
	LogHTTPServerShutdownSuccess errors.Error = "HTTP server shutdown successfully"

	// Server Errors.
	ErrFailedShutdownHTTPServer        errors.Error = "failed to shutdown HTTP server: %s"
	ErrQuitChannelNotAvailable         errors.Error = "quit channel not available"
	ErrServerPanicRecovered            errors.Error = "server panic recovered: %v\nStack: %s"
	ErrMaxPanicRecoveryAttemptsReached errors.Error = "max panic recovery attempts (%d) reached, shutting down"

	// Configuration Errors.
	ErrMissingEnvVar             errors.Error = "missing required environment variable: %s"
	ErrInvalidEnvVarValue        errors.Error = "invalid value for environment variable %s: %s"
	ErrAuthRequestWaitInvalid    errors.Error = "%s must be a whole number of hours, at least 1, not %q"
	ErrFailedLoadConfig          errors.Error = "failed to load configuration: %v"
	ErrFailedLoadBootstrapConfig errors.Error = "failed to load bootstrap configuration: %v"
	WarnTelarkConfigReadFailed   errors.Error = "failed to read the TelarkConfig, keeping the last value: %v"

	// Bootstrap Configuration Errors.
	ErrBootstrapAdminRequired     errors.Error = "bootstrap config must set the admin email (BOOTSTRAP_ADMIN)"
	ErrSelfRegistrationDisabled   errors.Error = "self-registration is disabled. contact your administrator"
	ErrSelfRegistrationSaveFailed errors.Error = "failed to save self-registration: status %d"
	ErrAuthAlertsSaveFailed       errors.Error = "failed to save auth alerts: status %d"

	// Enrollment Link Errors.
	ErrEnrollLinkSelf       errors.Error = "enrollment links are not for your own account. use Add on another device"
	ErrEnrollLinkBootstrap  errors.Error = "the bootstrap administrator is enrolled only with telark auth enroll"
	ErrEnrollLinkDeleting   errors.Error = "this user is being deleted"
	ErrEnrollLinkSuspended  errors.Error = "this user is suspended. reactivate the account first"
	ErrEnrollLinkAboveLevel errors.Error = "this user holds %s on %s, above your own level on that scope"
	ErrEnrollLinkRecovery   errors.Error = "this user already has a passkey. only the bootstrap administrator or an Admin on ALL can create a link"

	// User Deletion Errors.
	ErrCleanupSelfDelete       errors.Error = "you cannot delete your own account"
	ErrCleanupBootstrapManaged errors.Error = "this user is managed by the chart and cannot be deleted"

	// Role and Group Deletion Errors.
	ErrAuthzRemovedRoleExceedsCaller errors.Error = "role %s cannot be changed, removed or deleted: " +
		"it grants %s on %s, above your own level on that scope"

	// Validation Errors.
	ErrMissingRequiredFields      errors.Error = "credentialId, publicKey, deviceName and deviceType are required"
	ErrLastUsedServerSet          errors.Error = "lastUsedTimestamp is set by the server"
	ErrFailedGetConfig            errors.Error = "failed to get config: %v"
	ErrFailedGenerateSessionToken errors.Error = "failed to generate session token: %v"

	// Passkey Registration Errors.
	ErrInvalidResponseStructure     errors.Error = "invalid response structure"
	ErrMissingClientDataJSON        errors.Error = "missing clientDataJSON"
	ErrMissingCredentialID          errors.Error = "missing credential id"
	ErrAuthDataTooShort             errors.Error = "authData too short"
	ErrFailedDecodeCredentialID     errors.Error = "failed to decode credential ID: %v"
	ErrFailedDecodeClientDataJSON   errors.Error = "failed to decode clientDataJSON: %v"
	ErrFailedParseClientDataJSON    errors.Error = "failed to parse clientDataJSON: %v"
	ErrMissingChallengeInClientData errors.Error = "missing challenge in clientDataJSON"
	ErrFailedDecodeChallenge        errors.Error = "failed to decode challenge: %v"

	// OIDC Errors.
	ErrOIDCNotConfigured         errors.Error = "OIDC is not configured"
	ErrOIDCInvalidToken          errors.Error = "invalid OIDC token: %v"
	ErrOIDCInvalidJWKSet         errors.Error = "invalid JWK set: %v"
	ErrOIDCUnknownKid            errors.Error = "unknown JWK key id: %s"
	ErrOIDCUnexpectedAlg         errors.Error = "unexpected JWK algorithm: %s"
	ErrOIDCMissingEmail          errors.Error = "OIDC token missing email claim"
	ErrOIDCJWKSFetchFailed       errors.Error = "JWKS fetch failed: %v"
	ErrOIDCEmailNotVerified      errors.Error = "OIDC login requires a verified email address"
	ErrOIDCJITProvisioningFailed errors.Error = "OIDC JIT user provisioning failed: %v"
	ErrOIDCNonceMissing          errors.Error = "OIDC nonce is missing from token claims"
	ErrOIDCConfigLoadFailed      errors.Error = "failed to load OIDC config: %v"
	ErrOIDCConfigSaveFailed      errors.Error = "failed to save OIDC config: status %d"
	ErrOIDCClientIDRequired      errors.Error = "googleClientID is required when OIDC is enabled"
	ErrOIDCJWKTooLarge           errors.Error = "googleJwkJson must be at most %d bytes"
	ErrOIDCTrustSourceRequired   errors.Error = "OIDC requires either egressAllowed or a pinned googleJwkJson"
	ErrOIDCJWKUnreachable        errors.Error = "provider signing keys are unreachable: %v"
	ErrOIDCTrustFileRead         errors.Error = "failed to read the OIDC trust file: %v"
	ErrOIDCNonceInvalid          errors.Error = "OIDC nonce is invalid or has already been used"
	ErrOIDCNonceStoreFailed      errors.Error = "failed to store OIDC nonce: %v"
	ErrOIDCIdentityLookupFailed  errors.Error = "user identity lookup failed for identityHash=%s: %v"
	ErrOIDCEmailLookupFailed     errors.Error = "email lookup failed for identityHash=%s: %v"
	ErrOIDCCreateUserStatus      errors.Error = "CreateUser returned unexpected status %d: %s"
	ErrOIDCPostCreateLookup      errors.Error = "post-create identity lookup failed: %w"
	ErrOIDCNonceConsumeFailed    errors.Error = "OIDC nonce is invalid or has already been used: %v"
	ErrOIDCJWKSCacheFailed       errors.Error = "failed to cache JWKS in Redis: %v"
	ErrOIDCJWKSBadStatus         errors.Error = "JWKS endpoint returned status %d"
	ErrOIDCTokenInvalidDetail    errors.Error = "token invalid"
	ErrOIDCEmailAmbiguous        errors.Error = "more than one user holds this email; contact your administrator"
	ErrOIDCEmailAlreadyBound     errors.Error = "this email belongs to an account that already signs in another way; contact your administrator"
	ErrOIDCBootstrapPasskeyOnly  errors.Error = "the bootstrap administrator signs in with a passkey"
	// Wraps the cause, so the code of a refused session still reaches the response.
	ErrOIDCCreateSessionFailed errors.Error = "failed to create session: %w"

	// Redis Errors.
	ErrRedisClientUnavailable errors.Error = "redis client is not available — check REDIS_HOST and REDIS_PORT"
	ErrRedisEntryUnsigned     errors.Error = "cannot sign the redis entry: TELARK_AUTH_SIGNING_KEY is not set"

	// Async Worker Warnings.
	WarnAsyncWorkerFull         errors.Error = "async worker pool full, dropping housekeeping op"
	WarnAsyncWorkerFailed       errors.Error = "async housekeeping op timed out"
	WarnAsyncWorkerDrainTimeout errors.Error = "async worker drain timed out — some housekeeping ops may not have completed"

	// Enrollment Link Warnings.
	WarnEnrollNoticeFailed errors.Error = "enrollment link notice not delivered to identityHash=%s"
	WarnInviteCloseFailed  errors.Error = "failed to close the enrollment invite of identityHash=%s: %v"

	// Auth Request Errors.
	ErrAccountRecovering        errors.Error = "this account is being recovered by an auth request: try again shortly"
	ErrRecoveryFreezeLost       errors.Error = "the run stalled too long to stay safe: run telark auth enroll again"
	ErrBootstrapActionInvalid   errors.Error = "action must be approve, deny or add-passkey"
	ErrBootstrapNotHeld         errors.Error = "no passkey of the bootstrap account waits for this co-sign: register it again"
	ErrHeldPasskeyFailed        errors.Error = "holding a passkey of the bootstrap account for its co-sign failed: %v"
	ErrBootstrapRequestNotOpen  errors.Error = "this auth request can't be approved or denied: it isn't the bootstrap account's open request"
	ErrBootstrapNoPasskey       errors.Error = "the bootstrap account has no passkey to approve with"
	ErrBootstrapStatusFailed    errors.Error = "failed to read the bootstrap status: %v"
	ErrFailedDropEnrollTokens   errors.Error = "dropping the account's enrollment links failed: %v"
	WarnBootstrapSignInCancel   errors.Error = "a sign-in by the bootstrap account did not cancel request %s: status %d: %s"
	WarnBootstrapSignInNoStatus errors.Error = "a sign-in by the bootstrap account could not read its requests: %v"
	ErrRecoveryPasskey          errors.Error = "this passkey comes from an auth request recovery that didn't finish: run telark auth enroll again"
	ErrBootstrapSessionUnproven errors.Error = "this passkey isn't trusted for the bootstrap account: sign in with another of its " +
		"passkeys, or run telark auth enroll to add one"
	WarnBootstrapSessionRefused errors.Error = "the exporter refused the bootstrap session of identityHash=%s: %s"
	ErrAuthRequestRunLost       errors.Error = "another run took over: let it finish"
	// 15 minutes: a run's link window and its lock's TTL, rounded up.
	ErrAuthRequestRunBusy      errors.Error = "another run is in progress: try again within 15 minutes"
	ErrBootstrapDenyRecovering errors.Error = "an auth request is recovering this account right now: deny the request once " +
		"that run has ended, within 15 minutes"
	ErrBootstrapApproveRecover errors.Error = "a recovery can't be approved: it completes %d hours after it opened " +
		"unless the bootstrap account signs in or denies it"

	// Credential Verification Errors.
	ErrBackupEligibleFlagInconsistency errors.Error = "backup eligible flag inconsistency: stored (BE:%v, BS:%v) != login (BE:%v, BS:%v)"
	ErrCredentialNotFoundInAllowed     errors.Error = "credential not found in allowed credentials"
	ErrFailedMarshalCredentialBody     errors.Error = "failed to marshal credential body: %v"
	ErrFailedCreateCredentialRequest   errors.Error = "failed to create credential-only request: %v"
	ErrFailedParseCredentialRequest    errors.Error = "failed to parse credential request: %v"
)
