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

func InitAuthRequestWait() error {
	wait, err := hoursEnv(constants.AuthRequestWaitHoursEnv, constants.DefaultAuthRequestWaitHours, string(constants.ErrAuthRequestWaitInvalid))
	if err != nil {
		return err
	}
	authRequestWait = wait
	return nil
}

func GetAuthRequestWait() time.Duration {
	return authRequestWait
}

// Auth's session lifetime, read from the same value, so the exporter bounds a pinned session by it.
func InitSessionExpiry() error {
	expiry, err := hoursEnv(constants.SessionExpiryEnv, constants.DefaultSessionExpiryHours, string(constants.ErrSessionExpiryInvalid))
	if err != nil {
		return err
	}
	sessionExpiry = expiry
	return nil
}

// Empty means the default; anything but a whole number of hours, at least 1, stops the exporter.
func hoursEnv(env string, defaultHours int, invalid string) (time.Duration, error) {
	envVal := getEnv(env)
	if envVal == constants.EmptyString {
		return time.Duration(defaultHours) * time.Hour, nil
	}
	n, err := strconv.Atoi(envVal)
	if err != nil || n < constants.DefaultIncrementValue {
		return time.Duration(constants.DefaultInitValue), fmt.Errorf(invalid, env, envVal)
	}
	return time.Duration(n) * time.Hour, nil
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
