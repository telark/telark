package session

import (
	authdata "github.com/telark/telark/internal/api/auth"
	"github.com/telark/telark/services/exporter/internal/constants"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
	"github.com/telark/telark/services/exporter/internal/utils/auth/shared"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func ValidateSessionExpiration(resource *unstructured.Unstructured) (*authdata.Session, error) {
	session, err := UnstructuredToSession(resource)
	if err != nil {
		return nil, err
	}

	if session.ExpiresTimestamp == constants.EmptyString {
		return session, nil
	}

	if err := shared.ValidateExpiresAt(session.ExpiresTimestamp, constants.ErrSessionExpired); err != nil {
		return nil, err
	}

	return session, nil
}

// Single-admin mode serves admin alone: a replica still in RBAC mode during a switch can mint another account's session.
func ServedInMode(userID string) bool {
	return envmanager.RBACEnabled() || userID == constants.AdminUserName
}
