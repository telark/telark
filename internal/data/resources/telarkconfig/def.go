package telarkconfig

import "time"

const (
	TelarkConfigResourceName = "default"
	// Key of the OIDC trust Secret that holds the Google JWK set.
	OIDCSecretKey = "googleJwkJson"
)

const (
	FieldExcludedNamespaces = "excludedNamespaces"
	FieldAI                 = "ai"
	FieldSnapshots          = "snapshots"
	FieldCluster            = "cluster"
	FieldOIDC               = "oidc"
	FieldSelfRegistration   = "selfRegistration"
	FieldAIModel            = "model"
	FieldAIAutoAnalyze      = "autoAnalyze"
	FieldBootstrap          = "bootstrap"
	FieldAuthAlerts         = "authAlerts"
	FieldNotifyAdmins       = "notifyAdmins"
	FieldImages             = "images"
	FieldRegistrySecret     = "registrySecret"
)

// A completed auth request re-issues its token for 24 hours while no passkey was enrolled: never a setting.
const BootstrapReissueWindow = 24 * time.Hour

const (
	BootstrapKindRecover    = "recover"
	BootstrapKindReplace    = "replace"
	BootstrapStatePending   = "pending"
	BootstrapStateApproved  = "approved"
	BootstrapStateCanceled  = "canceled"
	BootstrapStateCompleted = "completed"
	BootstrapReasonSignedIn = "signed-in"
	BootstrapReasonDenied   = "denied"
	BootstrapReasonExpired  = "expired"
	// What anchored a passkey when no auth request did: the exporter copied in the passkeys the account had, or an
	// anchored passkey signed for it.
	BootstrapAddedBySeed   = "seed"
	BootstrapAddedByCoSign = "co-sign"
	generationBase         = 10
)

type TelarkConfig struct {
	AI                 AIConfig               `json:"ai"`
	Cluster            Cluster                `json:"cluster"`
	ExcludedNamespaces []string               `json:"excludedNamespaces,omitempty"`
	Snapshots          SnapshotsConfig        `json:"snapshots"`
	OIDC               OIDCConfig             `json:"oidc"`
	SelfRegistration   SelfRegistrationConfig `json:"selfRegistration"`
	AuthAlerts         AuthAlertsConfig       `json:"authAlerts"`
	Images             *ImagesConfig          `json:"images,omitempty"`
}

type AIConfig struct {
	Enabled     bool   `json:"enabled"`
	Model       string `json:"model"`
	AutoAnalyze bool   `json:"autoAnalyze"`
}

type Cluster struct {
	Version string `json:"version"`
}

type SnapshotsConfig struct {
	MaxPerApp int `json:"maxPerApp"`
}

// GoogleJWKJSON is the trust anchor for identity tokens when EgressAllowed is false. View only:
// it lives in the OIDC trust Secret under OIDCSecretKey and is never persisted in the CR.
type OIDCConfig struct {
	Enabled        bool   `json:"enabled"`
	GoogleClientID string `json:"googleClientID"`
	EgressAllowed  bool   `json:"egressAllowed"`
	GoogleJWKJSON  string `json:"googleJwkJson,omitempty"`
}

type SelfRegistrationConfig struct {
	Enabled bool `json:"enabled"`
}

type AuthAlertsConfig struct {
	NotifyAdmins bool `json:"notifyAdmins"`
}

type ImagesConfig struct {
	RegistrySecret *SecretRef      `json:"registrySecret,omitempty"`
	Scanning       *ScanningConfig `json:"scanning,omitempty"`
}

// Read only while the chart's scanner runs (services.scanner.enabled). A missing section reads as enabled, every 24 hours.
type ScanningConfig struct {
	Enabled             bool     `json:"enabled"`
	RescanIntervalHours int      `json:"rescanIntervalHours"`
	SkipRegistries      []string `json:"skipRegistries,omitempty"`
}

// A reference only: the Secret stays in its namespace, and the registry reader reads it in place.
type SecretRef struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

// Status only, outside TelarkConfig: the config PATCH refuses the key from every caller, and GET config never shows it.
type BootstrapStatus struct {
	UserID   string `json:"userID,omitempty"`
	Email    string `json:"email,omitempty"`
	PinnedAt string `json:"pinnedAt,omitempty"`
	// Raised by each freeze and each completed recovery: a write stamped with an older value is refused for good.
	Generation int64 `json:"generation,omitempty"`
	// The anchor: the passkeys the exporter trusts for the pinned account. Always sent: the status is written as a
	// merge patch, which empties a list only when the patch names it.
	Passkeys []BootstrapPasskey `json:"passkeys"`
	Freeze   *BootstrapFreeze   `json:"freeze,omitempty"`
	Requests []BootstrapRequest `json:"requests,omitempty"`
}

type BootstrapPasskey struct {
	CredentialID   string `json:"credentialId"`
	PublicKey      string `json:"publicKey"`
	AddedAt        string `json:"addedAt"`
	AddedBy        string `json:"addedBy,omitempty"`
	BackupEligible bool   `json:"backupEligible"`
}

// The last freeze of the pinned account, kept once it ended: ExpiresAt says until when it holds.
type BootstrapFreeze struct {
	RequestID string `json:"requestId,omitempty"`
	// Always sent, like Passkeys: the next freeze names no link, and a merge patch would keep the last one's.
	LinkDigest string `json:"linkDigest"`
	StartedAt  string `json:"startedAt"`
	ExpiresAt  string `json:"expiresAt"`
}

type BootstrapRequest struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	TargetEmail string `json:"targetEmail,omitempty"`
	RequestedBy string `json:"requestedBy,omitempty"`
	State       string `json:"state"`
	Reason      string `json:"reason,omitempty"`
	OpenedAt    string `json:"openedAt"`
	ApprovedAt  string `json:"approvedAt,omitempty"`
	CanceledAt  string `json:"canceledAt,omitempty"`
	CompletedAt string `json:"completedAt,omitempty"`
}
