package constants

import (
	"github.com/telark/telark/internal/data/errors"
	"github.com/telark/telark/internal/data/messages"
)

const (
	// Server.
	ErrResourceLookupFailed   errors.Error     = "resource lookup failed"
	InfServerStarting         messages.Message = "starting Server on port: 8080"
	InfServerExitedGracefully messages.Message = "server exited gracefully"

	// Startup seeding.
	InfSeedStarting          messages.Message = "[startup] reconciling built-in resources"
	InfSeedCategoriesMerged  messages.Message = "[startup] reconciled %d built-in categories"
	InfSeedTelarkConfigOK    messages.Message = "[startup] created the default TelarkConfig"
	InfSeedTelarkConfigKept  messages.Message = "[startup] the default TelarkConfig already exists, left untouched"
	ErrSeedRoleFailed        errors.Error     = "[startup] failed to reconcile built-in role %s: %v"
	ErrSeedCategoriesFailed  errors.Error     = "[startup] failed to reconcile built-in categories: %v"
	ErrSeedTelarkConfigFail  errors.Error     = "[startup] failed to create the default TelarkConfig: %v"
	ErrSeedExistsCheckFailed errors.Error     = "[startup] failed to check whether %s exists: %v"
	ErrSeedSpecEncodeFailed  errors.Error     = "[startup] failed to encode %s spec: %v"

	// Startup migrations.
	InfMigrationStepApplied   messages.Message = "[startup] applied migration step %d: %s"
	InfMigrationsCurrent      messages.Message = "[startup] stored data is at migration step %d"
	ErrMigrationRecordRead    errors.Error     = "[startup] failed to read the migration record in TelarkConfig: %w"
	ErrMigrationRecordWrite   errors.Error     = "[startup] failed to record migration step %d in TelarkConfig: %w"
	ErrMigrationStepFailed    errors.Error     = "[startup] migration step %d (%s) failed, the exporter retries it on its next start: %w"
	ErrMigrationRecordDropped errors.Error     = "[startup] TelarkConfig did not keep its migration record (status.lastMigration, " +
		"status.rollbackMigration), so its CRD is older than this exporter: upgrade telark-crds before the app"
	ErrMigrationDataNewer errors.Error = "[startup] refusing to start: the stored data is at migration step %d, more than one release " +
		"newer than this exporter's last step %d (starting needs step %d). Run a newer release, or restore the backup taken before the upgrade"
	WarnMigrationRecordLowered messages.Message = "[startup] the stored data is at migration step %d, one release newer than this " +
		"exporter: lowered the record to step %d, so the next upgrade runs the newer steps again"

	// Membership mirroring.
	ErrMembershipMirrorFailed    errors.Error     = "membership of %s could not be updated, retry the request: %v"
	ErrMembershipReconcileFailed errors.Error     = "[startup] membership reconcile failed: %v"
	ErrMembershipReconcilePatch  errors.Error     = "[startup] membership reconcile could not patch %s %s: %v"
	InfMembershipReconciled      messages.Message = "[startup] membership reconcile aligned %d users and %d groups to the user side"

	ErrCategoriesSpecNotFound    errors.Error     = "categories spec not found"
	ErrCategoriesSpecInvalid     errors.Error     = "categories spec is not an object"
	ErrFailedToUnmarshalCategory errors.Error     = "failed to unmarshal categories: %v"
	InfServerShuttingDown        messages.Message = "shutting down server..."
	InfServerForcedShutdown      messages.Message = "server forced to shutdown: %v"
	InfSuccessStatusMessage      messages.Message = "service is healthy"

	// Cache.
	InfExternalDeletionResourceNotFound messages.Message = "🗑️ [EXTERNAL DELETION] Resource %s not found"
	InfCacheInvalidatedSpecific         messages.Message = "🧹 [CACHE INVALIDATE] Invalidated cache for specific resource: %s/%s"
	ErrCacheGenerationBumpFailed        errors.Error     = "❌ [CACHE INVALIDATE] failed to bump the %s list generation: %v"
	// Optimizer.
	InfOptimizerCacheHit                  messages.Message = "✅ [CACHE HIT] RequestID: %s, Cache Key: %s"
	InfOptimizerCacheMiss                 messages.Message = "⚠️ [CACHE MISS] RequestID: %s, Cache Key: %s"
	InfOptimizerCacheStoreSkipped         messages.Message = "⚠️ [CACHE STORE SKIPPED] RequestID: %s, Status Code: %d"
	ErrOptimizerCacheStoreError           errors.Error     = "❌ [CACHE STORE ERROR] RequestID: %s, Error: %v"
	ErrOptimizerResponseSizeLimitExceeded errors.Error     = "❌ [RESPONSE SIZE_LIMIT_EXC] Response size limit exceeded (%d bytes), not caching"
	ErrOptimizerRenderBusy                errors.Error     = "list render capacity exhausted, retry later"
	WarnOptimizerRenderRefused            messages.Message = "⚠️ [RENDER REFUSED] RequestID: %s, Cache Key: %s"
	InfListRenderConcurrencyConfigured    messages.Message = "EXPORTER_LIST_RENDER_CONCURRENCY configured: %d"
	// Informers.
	InfApplicationInformerSynced       messages.Message = "application informer synced: %d applications in %s"
	WarnApplicationInformerNotSynced   messages.Message = "application informer not synced after %s: lists fall back to the apiserver"
	ErrApplicationInformerStartFailed  errors.Error     = "application informer start failed: %v"
	InfSessionInformerSynced           messages.Message = "session informer synced: %d sessions in %s"
	WarnSessionInformerNotSynced       messages.Message = "session informer not synced after %s: identities resolve against the apiserver"
	ErrSessionInformerStartFailed      errors.Error     = "session informer start failed: %v"
	InfTelarkConfigInformerSynced      messages.Message = "TelarkConfig informer synced: %d objects in %s"
	WarnTelarkConfigInformerNotSynced  messages.Message = "TelarkConfig informer not synced after %s: bootstrap proofs read the apiserver"
	ErrTelarkConfigInformerStartFailed errors.Error     = "TelarkConfig informer start failed: %v"
	// Readiness.
	InfNotReadyStatusMessage messages.Message = "service is not ready"

	// Certs.
	ErrCertDecodeBase64       errors.Error = "failed to decode base64 cert: %v"
	ErrCertParseFailed        errors.Error = "failed to parse cert: %v"
	ErrCertVerificationFailed errors.Error = "cert verification failed: %v"
	ErrCertInvalidExpiration  errors.Error = "cert is expired (on %s)"
	ErrCertInvalidPEM         errors.Error = "invalid PEM format in cert"

	// Env.
	ErrInvalidEnvVarName               errors.Error = "invalid env var name: %s"
	ErrEnvVarNotSet                    errors.Error = "env var %s is not set or is empty"
	ErrEnvVarExceedsMaxLength          errors.Error = "env var %s exceeds maximum length of %d characters"
	ErrEnvVarContainsInvalidCharacters errors.Error = "env var %s contains only whitespace or invalid characters"

	// Shared.
	ErrInvalidResourceTypeReturned errors.Error = "invalid resource type returned"
	ErrCreateSlotBusy              errors.Error = "create capacity exhausted, retry later"
	ErrUserPatchBusy               errors.Error = "account busy, retry later"
	ErrUnsupportedItemType         errors.Error = "unsupported item type: %T"
	ErrInvalidListOrEmptyItems     errors.Error = "invalid list or empty items"
	ErrItemIsNil                   errors.Error = "item is nil"
	ErrSpecFieldNotFound           errors.Error = "spec field not found"
	ErrSpecIsNotValidMap           errors.Error = "spec is not a valid map"

	// Auth Challenge.
	ErrChallengeExpired             errors.Error = "challenge has expired"
	ErrFailedToListResources        errors.Error = "failed to list %s resources: %v"
	ErrFailedToGenerateResourceName errors.Error = "failed to generate challenge name: %v"
	ErrFailedToMarshalSpec          errors.Error = "failed to marshal spec: %v"
	ErrUserNotFound                 errors.Error = "user not found"
	ErrUserBeingDeleted             errors.Error = "user is being deleted"
	WarnUserSessionsPurgeFailed     errors.Error = "sessions of deleted user %s not purged, the cleanup sweeper will retry: %v"
	WarnUserPasskeysPurgeFailed     errors.Error = "passkeys of deleted user %s not purged: %v"
	WarnMembershipsNotStripped      errors.Error = "memberships of deleted %s %s not stripped, the cleanup sweeper will retry: %v"
	ErrUsernameAlreadyExists        errors.Error = "user with this username already exists"
	ErrUsernameCannotBeEmpty        errors.Error = "username cannot be empty"
	ErrEmailAlreadyExists           errors.Error = "user with this email already exists"
	ErrIdentityAlreadyExists        errors.Error = "user with this identity already exists"

	// Group.
	ErrGroupNotFound          errors.Error = "group not found"
	ErrGroupNameCannotBeEmpty errors.Error = "group name cannot be empty"
	ErrGroupNameAlreadyExists errors.Error = "a group with this name already exists"

	// Role.
	ErrRoleNotFound                     errors.Error = "role not found"
	ErrRoleNameCannotBeEmpty            errors.Error = "role name cannot be empty"
	ErrRoleNameAlreadyExists            errors.Error = "a role with this name already exists"
	ErrRoleDescriptionRequired          errors.Error = "description is required"
	ErrRoleCategoryRefRequired          errors.Error = "catID is required"
	ErrRoleScopesAndPermissionsRequired errors.Error = "scopesAndPermissions is required"
	ErrRoleValidityRequired             errors.Error = "validity is required"
	ErrRoleProtectionRequired           errors.Error = "protection is required"
	ErrRoleModificationPrevented        errors.Error = "role modification is prevented by protection flags"
	ErrRoleScopeChangesPrevented        errors.Error = "scope changes are prevented by protection flags"
	ErrRoleNameLocked                   errors.Error = "the role name is locked by protection flags"
	ErrRoleCategoryLocked               errors.Error = "the role category is locked by protection flags"
	ErrRolePriorityExceedsLimit         errors.Error = "role priority must be less than the built-in role priority boost"
	ErrRoleDenyRuleUnknown              errors.Error = "deny rule %q is not a known rule of scope %q: " +
		"expected <scope>.<rule>.deny, such as applications.rollbackapplication.deny"

	// Category.
	ErrCategoryNotFound            errors.Error = "category not found"
	ErrCategoryNameCannotBeEmpty   errors.Error = "category name cannot be empty"
	ErrCategoryScopeCannotBeEmpty  errors.Error = "category scope cannot be empty"
	ErrCategoryCannotDeleteLast    errors.Error = "cannot delete the last remaining category. At least one category must exist"
	ErrCategoriesCRDNotFound       errors.Error = "categories CRD not found"
	ErrFailedToCreateCategoriesCRD errors.Error = "failed to create categories CRD: %v"
	ErrFailedToUpdateCategoriesCRD errors.Error = "failed to update categories CRD: %v"
	ErrCategoryBuiltInImmutable    errors.Error = "built-in categories cannot be modified or deleted"
	ErrCategoryBuiltInTypeReserved errors.Error = "the built-in category type is reserved"
	ErrCategoryNameAlreadyExists   errors.Error = "a category with this name already exists in this scope"
	ErrCategoryInUse               errors.Error = "Items still using this category: %d. Move them to another category first"
	ErrCategoryUsersListInvalid    errors.Error = "invalid category users list format"

	// Global config.
	ErrConfigPatchFailed   errors.Error = "failed to patch config"
	ErrConfigInvalidType   errors.Error = "invalid config type"
	ErrConfigInvalidReply  errors.Error = "invalid config response type"
	InfConfigImagesChanged errors.Error = "config: user %q set spec.images to %q"
	ErrConfigInvalidField  errors.Error = "invalid config value for %s"

	// Application.
	ErrApplicationFieldNotString errors.Error = "%s must be a string"

	// User Session.
	ErrSessionListFormatInvalid         errors.Error = "invalid session list format"
	ErrSessionFieldRequired             errors.Error = "session field is required"
	ErrSessionSpecNotFound              errors.Error = "session spec not found"
	ErrSessionSpecInvalid               errors.Error = "invalid session spec"
	ErrSessionExpired                   errors.Error = "session has expired"
	ErrSessionExpiresInPast             errors.Error = "expiresAt must be in the future"
	ErrSessionNotFound                  errors.Error = "session not found"
	ErrSessionSelfRefWithoutToken       errors.Error = "the self session requires X-Session-Token"
	ErrSessionRefNotAName               errors.Error = "X-Session-Token must carry a session token or a session name"
	ErrSessionNameInvalid               errors.Error = "the path must name a session (session-<sha256>)"
	ErrSessionPatchOnlyExpiresTimestamp errors.Error = "patch operation only allows updating expiresTimestamp field"
	ErrFailedToUnmarshalSession         errors.Error = "failed to unmarshal session: %v"

	// User Passkey.
	ErrPasskeyListFormatInvalid         errors.Error = "invalid passkey list format"
	ErrPasskeyFieldRequired             errors.Error = "passkey field is required"
	ErrPasskeyNotFound                  errors.Error = "passkey not found"
	ErrPasskeyCredentialIDAlreadyExists errors.Error = "passkey with this credentialId already exists for this user"
	ErrPasskeyPatchOnlyAllowedFields    errors.Error = "patch operation only allows updating deviceName and lastUsedTimestamp fields"
	ErrPasskeyInvalidDeviceType         errors.Error = "invalid deviceType %s, must be either 'platform' or 'cross-platform'"
	ErrPasskeyCannotDeleteLast          errors.Error = "cannot delete last passkey for user"

	// Notifications.
	ErrNotificationNotFound errors.Error     = "notification not found"
	NotifRolesGranted       messages.Message = "Granted %s."
	NotifRolesRevoked       messages.Message = "Revoked %s."
	NotifOneRole            messages.Message = "1 role"
	NotifRoleCount          messages.Message = "%d roles"
	NotifSentenceSeparator                   = " "

	// Cert.
	ErrCertCertificateNotYetValid  errors.Error = "certificate not yet valid: %s"
	ErrCertInvalidBasicConstraints errors.Error = "invalid basic constraints for CA certificate"
	ErrCertCAKeyUsageMissing       errors.Error = "CA certificate missing key usage: cert sign"
	ErrCertRSAKeyTooShort          errors.Error = "RSA key too short: %d bits"
	ErrCertECDSATooWeak            errors.Error = "ECDSA curve too weak: P-224"
	ErrCertUnsupportedKeyType      errors.Error = "unsupported key type for certificate"

	// Time Validation.
	ErrTimeValidationFailed errors.Error = "time validation failed: %v"

	// User.
	ErrUsernameNotFound  errors.Error = "username not found in user spec"
	ErrFailedToListUsers errors.Error = "failed to list users: %v"
	ErrUserIDsRequired   errors.Error = "the ids query param must name at least one user id"
	ErrUserIDsTooMany    errors.Error = "at most %d user ids per request"

	// Common.
	ErrUnknownError errors.Error = "unknown error"

	// shared.
	ErrFailedToGenerateID        errors.Error = "failed to generate ID after %d attempts"
	ErrInsufficientHexCharacters errors.Error = "insufficient hex characters"

	// Snapshot.
	InfSnapshotsPathConfigured               messages.Message = "SNAPSHOTS_PATH configured: %s"
	InfSnapshotsMaxVersionsConfigured        messages.Message = "SNAPSHOTS_MAX_VERSIONS configured: %d"
	ErrSnapshotIDRequired                    errors.Error     = "snapshot id is required"
	ErrSnapshotScopeRequired                 errors.Error     = "snapshot scope is required"
	ErrSnapshotManifestRequired              errors.Error     = "snapshot manifest is required"
	ErrSnapshotWriteFailed                   errors.Error     = "failed to write snapshot to disk"
	ErrSnapshotReadFailed                    errors.Error     = "failed to read snapshot from disk"
	ErrSnapshotNotFound                      errors.Error     = "snapshot not found"
	InfSnapshotCreateSuccessful              messages.Message = "snapshot created"
	InfSnapshotRetrievalSuccessful           messages.Message = "snapshot retrieved"
	InfSnapshotInfosRetrievalSuccessful      messages.Message = "snapshot infos retrieved"
	InfSnapshotDeleteSuccessful              messages.Message = "snapshot deleted"
	ErrSnapshotDeleteFailed                  errors.Error     = "failed to delete snapshot from disk"
	ErrSnapshotDeleteContext                 errors.Error     = "snapshot delete failed id=%s path=%s error=%v"
	ErrSnapshotGenerationForDelete           errors.Error     = "an explicit generation is required to delete a snapshot"
	ErrSnapshotPathOutsideBase               errors.Error     = "resolved snapshot path is outside the snapshots directory"
	ErrSnapshotPathOutsideBaseContext        errors.Error     = "snapshot path escaped base id=%s path=%s base=%s"
	ErrSnapshotReadContext                   errors.Error     = "snapshot read failed id=%s path=%s error=%v"
	ErrSnapshotDecodeContext                 errors.Error     = "snapshot decode failed id=%s path=%s error=%v"
	ErrSnapshotTempCreateContext             errors.Error     = "snapshot temp file create failed id=%s path=%s error=%v"
	ErrSnapshotTempWriteContext              errors.Error     = "snapshot temp write failed id=%s path=%s error=%v"
	ErrSnapshotTempCloseContext              errors.Error     = "snapshot temp close failed id=%s path=%s error=%v"
	ErrSnapshotRenameContext                 errors.Error     = "snapshot rename failed id=%s path=%s error=%v"
	WarnSnapshotFileStatFailed               messages.Message = "snapshot file stat failed id=%s path=%s error=%v"
	WarnSnapshotPVCStatFailed                messages.Message = "snapshot snapshots path usage walk failed path=%s error=%v"
	WarnSnapshotPVCGetFailed                 messages.Message = "snapshot pvc get failed name=%s namespace=%s error=%v"
	InfSnapshotsPVCConfigured                messages.Message = "SNAPSHOTS_PVC configured: namespace=%s name=%s"
	ErrSnapshotManifestBuildFailed           errors.Error     = "failed to build manifest"
	ErrSnapshotNotFoundByIDScope             errors.Error     = "snapshot not found for id=%s scope=%s"
	InfSnapshotRetentionDeleted              messages.Message = "Retention: deleted %s"
	OperationBadRequest                      messages.Message = "Bad Request"
	OperationNotFound                        messages.Message = "Not Found"
	OperationInternalServerError             messages.Message = "Internal Server Error"
	ErrSnapshotRetentionFailed               errors.Error     = "failed to apply snapshot retention policy: path=%s error=%v"
	ErrSnapshotRetentionPolicyFailed         errors.Error     = "failed to apply snapshot retention policy: scope=%s id=%s error=%v"
	WarnApplicationHistoryRegressionRejected messages.Message = "[applications] %s: patch history generation %d " +
		"behind stored %d, history and snapshots ignored"
	WarnApplicationHistoryGuardSkipped messages.Message = "[applications] %s: history guard could not read stored state: %v"
	ErrSnapshotScopeNotRegistered      errors.Error     = "scope '%s' is not registered. Registered scopes: %s"
	ErrSnapshotNamespaceRequired       errors.Error     = "namespace is required for scope '%s'"
	ErrSnapshotGenerationRequired      errors.Error     = "generation is required and must be > 0"
	ErrSnapshotIDSimpleRequired        errors.Error     = "id is required"
	ErrSnapshotScopeSimpleRequired     errors.Error     = "scope is required"
	ErrSnapshotManifestSimpleRequired  errors.Error     = "manifest is required"
	ErrSnapshotInvalidInt              errors.Error     = "invalid"
	ErrSnapshotNotFoundByTarget        errors.Error     = "snapshot not found: id=%s scope=%s namespace=%s generation=%s"
	ErrSnapshotScopeRootCreateFailed   errors.Error     = "failed to create snapshot scope root: scope=%s error=%v"
	InfSnapshotGCIntervalConfigured    messages.Message = "SNAPSHOT_GC_INTERVAL_SEC configured: %s"
	InfSnapshotGCDisabled              messages.Message = "snapshot gc disabled"
	InfSnapshotGCSwept                 messages.Message = "snapshot gc: scanned=%d referenced=%d removed=%d dirs=%d"
	WarnSnapshotGCListFailed           messages.Message = "snapshot gc skipped: %v"
	WarnSnapshotGCSkippedNoRefs        messages.Message = "snapshot gc skipped: no application references any snapshot"
	ErrSnapshotGCListFailed            errors.Error     = "application list failed status=%d error=%v"
	ErrSnapshotGCListInvalid           errors.Error     = "application list has unexpected type %T"
	InfSnapshotStatsRefreshConfigured  messages.Message = "SNAPSHOT_STATS_REFRESH_SEC configured: %s"
	InfSnapshotStatsRefreshDisabled    messages.Message = "snapshot stats refresh disabled: walking per request"
	InfSnapshotStatsRefreshed          messages.Message = "snapshot stats refreshed: snapshots=%d bytes=%d took=%s"

	// Reports.
	InfReportsPathConfigured   messages.Message = "REPORTS_PATH configured: %s"
	ErrReportsRootCreateFailed errors.Error     = "reports root create failed path=%s error=%v"
	ErrReportWriteFailed       errors.Error     = "report write failed stage=%d id=%s path=%s error=%v"
	ErrReportNotFound          errors.Error     = "report not found"
	ErrReportBadFormat         errors.Error     = "report format is not supported"
	ErrReportBadID             errors.Error     = "report or plan id is not a safe path segment"
	ErrReportBodyTooLarge      errors.Error     = "report body exceeds the size limit"
	ErrReportInvalidLedger     errors.Error     = "report ledger is not valid JSON"
	ErrReportBadFilter         errors.Error     = "report list filter is invalid"
	WarnReportsSweepListFailed messages.Message = "reports sweep skipped: %v"
	WarnReportsGCPanic         messages.Message = "reports gc panic recovered: %v"
	InfReportsSwept            messages.Message = "reports sweep removed=%d temps=%d scanned=%d"
	InfReportsGCDisabled       messages.Message = "reports gc disabled"
	InfReportsStorageRetrieved messages.Message = "reports storage retrieved"
	WarnReportsStorageWalk     messages.Message = "reports storage walk failed path=%s error=%v"
	WarnReportsPVCGetFailed    messages.Message = "reports pvc get failed name=%s namespace=%s error=%v"

	// Storage copy.
	InfCopyTreeCopied messages.Message = "copied %d file(s) from %s to %s"
	ErrCopyTreeFailed errors.Error     = "copy from %s to %s failed: %v"
	ErrCopyTreeUsage  errors.Error     = "usage: copy-tree <from> <to> [<from> <to>...]"

	// Key copy.
	InfCopyKeysCopied   messages.Message = "copied %d key(s) from %s to %s"
	ErrCopyKeysFailed   errors.Error     = "copy from %s to %s failed: %v"
	ErrCopyKeysUsage    errors.Error     = "usage: copy-keys <source host:port> <target host:port>, with the source's password in REDIS_PASSWORD"
	ErrCopyKeysDatabase errors.Error     = "database %d: %w"
	ErrCopyKeysKey      errors.Error     = "key %q: %w"
	ErrCopyKeysType     errors.Error     = "type %q is not one this copy knows"

	// Notifications.
	WarnNotifStreamReadFailed   messages.Message = "notification change stream read failed, open streams refetch once it recovers: %v"
	WarnWebhookEventQueueFailed messages.Message = "failed to queue %s for webhooks: %v"
	ErrWebhookEventUnsigned     errors.Error     = "no TELARK_EVENTS_SIGNING_KEY to sign the webhook event with"
)
