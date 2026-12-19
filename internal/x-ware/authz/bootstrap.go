package authz

import (
	"net/http"
	"os"
	"strconv"

	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/router"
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
	return CookieName(constants.CookieSession)
}

// The name a cookie of this install goes by: prefixed like the session's, so no sibling host plants it either.
func CookieName(name string) string {
	if hostOnly, err := strconv.ParseBool(os.Getenv(constants.EnvSessionCookieHostPrefix)); err == nil && hostOnly {
		return constants.CookieSessionHostPrefix + name
	}
	return name
}
