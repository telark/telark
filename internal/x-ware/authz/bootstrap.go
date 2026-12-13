package authz

import (
	"net/http"
	"os"
	"strconv"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/router"
)

func NewFromEnv(
	resolver Resolver, requirements map[string]Requirement, services ServiceVerifier, callers map[string][]string,
) (func(http.Handler) http.Handler, error) {
	return New(Config{
		Resolver:     resolver,
		Requirements: requirements,
		RouteKey:     router.KeyFromRequest,
		Services:     services,
		Callers:      callers,
	})
}

// One name per install, never a fallback to the other: a fallback would read a plain cookie a sibling host planted.
func SessionCookieName() string {
	return CookieName(dataconstants.CookieSession)
}

// The name a cookie of this install goes by: prefixed like the session's, so no sibling host plants it either.
func CookieName(name string) string {
	if hostOnly, err := strconv.ParseBool(os.Getenv(dataconstants.EnvSessionCookieHostPrefix)); err == nil && hostOnly {
		return dataconstants.CookieSessionHostPrefix + name
	}
	return name
}
