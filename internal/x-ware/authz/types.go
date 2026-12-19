package authz

import (
	"context"
	"crypto/sha256"
	"net/http"
	"sync"
	"time"

	roledata "github.com/telark/telark/internal/api/resources/role"
	authenticationclient "k8s.io/client-go/kubernetes/typed/authentication/v1"
)

type (
	Access     int
	contextKey struct{}
)

const (
	AccessScoped Access = iota
	AccessPublic
	AccessInternal
	AccessAuthenticated
)

type Requirement struct {
	Access   Access
	Scope    string
	MinLevel roledata.PermissionLevel
	// Deny identifier from RuleKey; a role listing it in the scope's Rules is
	// refused the action. Empty for actions a role cannot single out.
	Rule string
	// Set when an install's mode turns the route off: every caller gets 403 with this code.
	Disabled string
}

type Grants struct {
	Levels map[string]roledata.PermissionLevel
	Denied map[string][]string
}

type Identity struct {
	UserID   string
	Internal bool
	Grants   Grants
}

// An invalid token answers ErrServiceTokenInvalid; any other error is an outage.
type ServiceVerifier interface {
	ServiceForToken(ctx context.Context, token string) (string, error)
}

type (
	serviceVerdict struct {
		service string
		expires time.Time
	}
	tokenReviewVerifier struct {
		reviews  authenticationclient.TokenReviewInterface
		accounts map[string]string
		mu       sync.Mutex
		verdicts map[[sha256.Size]byte]serviceVerdict
	}
)

// RequestVerifier checks the signatures of SignRequest. It remembers them in memory, so a restart forgets them.
type RequestVerifier struct {
	key  string
	mu   sync.Mutex
	seen map[string]time.Time
}

type Resolver interface {
	UserIDForToken(token string) (string, error)
	GrantsForUser(userID string) (Grants, error)
}

type (
	RouteKeyFunc func(r *http.Request) string
	Config       struct {
		Resolver Resolver
		// Requirements must cover every route: a missing key denies.
		Requirements map[string]Requirement
		RouteKey     RouteKeyFunc
		// Nil where no service calls in: every service token is then refused.
		Services ServiceVerifier
		// The services each route takes calls from: a service is refused on every route that does not list it.
		Callers map[string][]string
	}
)
