package session

import authdata "github.com/telark/telark/internal/api/auth"

// The list endpoint answers spec plus a metadata subset; only the name is needed
// to address a session without its token.
type (
	sessionMetadata struct {
		Name string `json:"name"`
	}
	sessionRef struct {
		Metadata sessionMetadata `json:"metadata"`
	}
	// The browser sends only the password; auth adds the session it made before relaying to the exporter.
	AdminSessionRequest struct {
		Password string            `json:"password"`
		Session  *authdata.Session `json:"session,omitempty"`
	}
	AdminPasswordChange struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
)
