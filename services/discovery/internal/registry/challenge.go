package registry

import (
	"strings"

	"github.com/telark/telark/services/discovery/internal/constants"
	"golang.org/x/net/publicsuffix"
)

// parseChallenge reads the first WWW-Authenticate value the reader can answer.
func parseChallenge(headers []string) (challenge, bool) {
	for _, header := range headers {
		scheme, rest, _ := strings.Cut(strings.TrimSpace(header), constants.SpaceSeparator)
		if strings.EqualFold(scheme, constants.RegistryBasic) {
			return challenge{basic: true}, true
		}
		if !strings.EqualFold(scheme, constants.RegistryBearer) {
			continue
		}
		params := challengeParams(rest)
		if realm := params[constants.RegistryParamRealm]; realm != constants.EmptyString {
			return challenge{realm: realm, service: params[constants.RegistryParamService]}, true
		}
	}
	return challenge{}, false
}

// A quoted value may hold a comma (scope="repository:a:pull,push"), so the split follows the quotes.
func challengeParams(rest string) map[string]string {
	params := map[string]string{}
	quoted := false
	start := constants.DefaultInitValue
	add := func(part string) {
		key, value, _ := strings.Cut(part, constants.RegistryEquals)
		if len(params) < constants.RegistryMaxChallengeParams {
			params[strings.ToLower(strings.TrimSpace(key))] = strings.Trim(strings.TrimSpace(value), string(constants.RegistryQuote))
		}
	}
	for i, r := range rest {
		switch {
		case r == constants.RegistryQuote:
			quoted = !quoted
		case r == constants.RegistryComma && !quoted:
			add(rest[start:i])
			start = i + constants.DefaultAddValue
		default:
		}
	}
	add(rest[start:])
	return params
}

// sameDomain holds for the registry's own host and for a host under the same registrable domain
// (registry-1.docker.io and auth.docker.io). An address or a bare name only matches itself.
func sameDomain(host, registry string) bool {
	if strings.EqualFold(host, registry) {
		return true
	}
	a, errA := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(host))
	b, errB := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(registry))
	return errA == nil && errB == nil && a == b
}
