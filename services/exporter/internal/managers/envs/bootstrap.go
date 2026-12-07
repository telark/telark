package envs

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/telark/telark/services/exporter/internal/constants"
)

var (
	bootstrapAdminEmail  string
	deviceBoundOnly      bool
	authRequestWait      = time.Duration(constants.DefaultAuthRequestWaitHours) * time.Hour
	authRequestRetention = constants.DefaultAuthRequestRetentionDays * constants.AuthRequestDay
	sessionExpiry        = time.Duration(constants.DefaultSessionExpiryHours) * time.Hour
)

// The mailbox auth reserves for the bootstrap admin, compared trimmed and lowercased.
func InitBootstrapAdmin() {
	bootstrapAdminEmail = strings.ToLower(strings.TrimSpace(getEnv(constants.BootstrapAdminEnv)))
}

func GetBootstrapAdmin() string {
	return bootstrapAdminEmail
}

// Empty means off; anything else that is no boolean stops the exporter, so a typo never leaves the policy off.
func InitDeviceBoundOnly() error {
	envVal := getEnv(constants.DeviceBoundOnlyEnv)
	if envVal == constants.EmptyString {
		deviceBoundOnly = false
		return nil
	}
	on, err := strconv.ParseBool(envVal)
	if err != nil {
		return fmt.Errorf(string(constants.ErrDeviceBoundOnlyInvalid), constants.DeviceBoundOnlyEnv, envVal)
	}
	deviceBoundOnly = on
	return nil
}

func DeviceBoundOnly() bool {
	return deviceBoundOnly
}

// Empty means the default; anything but a whole number of hours, at least 1, stops the exporter.
func InitAuthRequestWait() error {
	envVal := getEnv(constants.AuthRequestWaitHoursEnv)
	if envVal == constants.EmptyString {
		authRequestWait = time.Duration(constants.DefaultAuthRequestWaitHours) * time.Hour
		return nil
	}
	n, err := strconv.Atoi(envVal)
	if err != nil || n < constants.DefaultIncrementValue {
		return fmt.Errorf(string(constants.ErrAuthRequestWaitInvalid), constants.AuthRequestWaitHoursEnv, envVal)
	}
	authRequestWait = time.Duration(n) * time.Hour
	return nil
}

func GetAuthRequestWait() time.Duration {
	return authRequestWait
}

// Auth's session lifetime, read from the same value, so the exporter bounds a pinned session by it. Empty means the
// default; anything but a whole number of hours, at least 1, stops the exporter.
func InitSessionExpiry() error {
	envVal := getEnv(constants.SessionExpiryEnv)
	if envVal == constants.EmptyString {
		sessionExpiry = time.Duration(constants.DefaultSessionExpiryHours) * time.Hour
		return nil
	}
	n, err := strconv.Atoi(envVal)
	if err != nil || n < constants.DefaultIncrementValue {
		return fmt.Errorf(string(constants.ErrSessionExpiryInvalid), constants.SessionExpiryEnv, envVal)
	}
	sessionExpiry = time.Duration(n) * time.Hour
	return nil
}

func GetSessionExpiry() time.Duration {
	return sessionExpiry
}

// Empty means the default; anything but a whole number of days, at least 1, stops the exporter.
func InitAuthRequestRetention() error {
	envVal := getEnv(constants.AuthRequestRetentionDaysEnv)
	if envVal == constants.EmptyString {
		authRequestRetention = constants.DefaultAuthRequestRetentionDays * constants.AuthRequestDay
		return nil
	}
	n, err := strconv.Atoi(envVal)
	if err != nil || n < constants.DefaultIncrementValue {
		return fmt.Errorf(string(constants.ErrAuthRequestRetentionInvalid), constants.AuthRequestRetentionDaysEnv, envVal)
	}
	authRequestRetention = time.Duration(n) * constants.AuthRequestDay
	return nil
}

func GetAuthRequestRetention() time.Duration {
	return authRequestRetention
}
