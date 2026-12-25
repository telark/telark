package config

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/services/discovery/internal/constants"
)

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == constants.EmptyString {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= constants.DefaultInitValue {
		return fallback
	}
	return n
}

func envIntAllowZero(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == constants.EmptyString {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < constants.DefaultInitValue {
		return fallback
	}
	return n
}

func envDurationSec(key string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == constants.EmptyString {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= constants.DefaultInitValue {
		return fallback
	}
	return time.Duration(n) * time.Second
}
