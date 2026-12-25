package constants

import (
	"time"

	"github.com/telark/telark/internal/api/errors"
)

const (
	EnvAdminCredentialSecretName = "ADMIN_CREDENTIAL_SECRET_NAME"
	EnvInitialAdminSecretName    = "INITIAL_ADMIN_SECRET_NAME"
	AdminUserName                = "admin"
	AdminFullName                = "Admin"
	AdminPasswordHashKey         = "passwordHash"
	InitialAdminPasswordKey      = "password"
	AdminSessionField            = "session"
	AdminCredentialTimeout       = 30 * time.Second
	AdminPasswordMinBytes        = 12
	// bcrypt refuses a longer password.
	AdminPasswordMaxBytes = 72
	// The users CRD requires an email; the single admin never receives mail.
	AdminEmail = "admin@telark.local"
)

const (
	ErrAdminPasswordWrong  errors.Error = "the password is wrong"
	ErrAdminPasswordLength errors.Error = "the new password must be 12 to 72 bytes"
	ErrAdminSessionMissing errors.Error = "the request names no session"
	ErrAdminPasswordRead   errors.Error = "failed to read %s, the admin credential Secret: %w"
	ErrAdminPasswordWrite  errors.Error = "failed to change the admin password: %w"
)

const (
	ErrAdminSecretNamesMissing errors.Error = "[startup] RBAC is off, so %s and %s must both be set"
	ErrAdminCredentialClient   errors.Error = "[startup] admin credential: kubernetes client unavailable: %w"
	ErrAdminCredentialRead     errors.Error = "[startup] failed to read %s, the admin credential Secret: %w"
	ErrAdminCredentialWrite    errors.Error = "[startup] failed to write %s, the admin credential Secret: %w"
	ErrAdminCredentialRaceLost errors.Error = "[startup] %s changed during generation and holds no hash: %w"
	ErrInitialAdminSecretWrite errors.Error = "[startup] failed to write %s, so the admin hash was cleared: %w"
	ErrAdminSessionSweepFailed errors.Error = "[startup] failed to delete the sessions of accounts other than admin: %w"
	ErrAdminSeedFailed         errors.Error = "[startup] failed to seed the admin user: %w"
	ErrAdminUserNotPlain       errors.Error = "the stored %s user must be active and hold only the %s role, " +
		"with no group, linked identity or bootstrap mark, so delete that User to reseed it"
	ErrAdminRemovalFailed       errors.Error = "[startup] RBAC is on, and removing the admin user and its sessions failed: %w"
	InfAdminCredentialGenerated errors.Error = "admin sign-in generated and published in %s"
)
