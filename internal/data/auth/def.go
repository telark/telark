package auth

type AuthChallenge struct {
	Challenge        string `json:"challenge"`
	UserID           string `json:"userId"`
	CreatedTimestamp string `json:"createdTimestamp"`
	ExpiresTimestamp string `json:"expiresTimestamp"`
	// The bootstrap generation the ceremony began under, empty for every account but the pinned one.
	Generation string `json:"-"`
}

// What auth read when a ceremony began: the bootstrap generation, and the digest of the enrollment link that opened
// it, if one did. It travels with each write the ceremony ends in.
type Stamp struct {
	Generation string
	Link       string
}

type Passkey struct {
	UserID            string  `json:"userId"`
	CredentialID      string  `json:"credentialId"`
	PublicKey         string  `json:"publicKey"`
	DeviceName        string  `json:"deviceName"`
	DeviceType        string  `json:"deviceType"` // "platform" or "cross-platform"
	CreationTimestamp *string `json:"creationTimestamp,omitempty"`
	LastUsedTimestamp *string `json:"lastUsedTimestamp,omitempty"`
	BackupEligible    bool    `json:"backupEligible"` // Backup Eligible flag from WebAuthn authenticator data
	BackupState       bool    `json:"backupState"`    // Backup State flag from WebAuthn authenticator data
}

type Session struct {
	UserID           string         `json:"userId"`
	SessionToken     string         `json:"sessionToken,omitempty"`
	CreatedTimestamp string         `json:"createdTimestamp"`
	ExpiresTimestamp string         `json:"expiresTimestamp"`
	IPAddress        *string        `json:"ipAddress,omitempty"`
	DeviceMetadata   DeviceMetadata `json:"deviceMetadata"`
	// The sign-in's WebAuthn assertion as JSON, kept for the pinned bootstrap account only: the exporter takes the
	// session as that account's while one of its anchored passkeys signed for the session's name and times.
	Proof string `json:"proof,omitempty"`
}

type DeviceMetadata struct {
	Browser   *string `json:"browser,omitempty"`
	Device    *string `json:"device,omitempty"`
	OS        *string `json:"os,omitempty"`
	Location  *string `json:"location,omitempty"`
	UserAgent *string `json:"userAgent,omitempty"`
}
