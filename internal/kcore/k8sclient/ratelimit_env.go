package k8sclient

import (
	"os"
	"strconv"
	"strings"

	"github.com/telark/telark/internal/kcore/constants"
)

const minRateLimitValue = 0

// ApplyRESTClientRateLimitFromEnv sets the shared client's rate limit from the
// environment, keeping the default whenever a variable is unset or unusable.
func ApplyRESTClientRateLimitFromEnv(env RateLimitEnv) {
	SetRESTClientRateLimit(float32(qpsFromEnv(env)), burstFromEnv(env))
}

func qpsFromEnv(env RateLimitEnv) float64 {
	raw := strings.TrimSpace(os.Getenv(env.QPSVar))
	if raw == constants.EmptyString {
		return env.DefaultQPS
	}

	value, err := strconv.ParseFloat(raw, constants.Base64)
	if err != nil || value <= minRateLimitValue {
		return env.DefaultQPS
	}

	return value
}

func burstFromEnv(env RateLimitEnv) int {
	raw := strings.TrimSpace(os.Getenv(env.BurstVar))
	if raw == constants.EmptyString {
		return env.DefaultBurst
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value <= minRateLimitValue {
		return env.DefaultBurst
	}

	return value
}
