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
	rbacEnabled          bool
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

// No default: a missing or mistyped value stops the exporter rather than guess the mode.
func InitRBACEnabled() error {
	on, err := featureFlag(constants.RBACEnabledEnv)
	if err != nil {
		return err
	}
	rbacEnabled = on
	return nil
}

func featureFlag(name string) (bool, error) {
	envVal := getEnv(name)
	on, err := strconv.ParseBool(envVal)
	if err != nil {
		return false, fmt.Errorf(string(constants.ErrFeatureFlagInvalid), name, envVal)
	}
	return on, nil
}

func RBACEnabled() bool {
	return rbacEnabled
}

// The chart derives both names from the release, so a missing one is a broken install, never a default.
func AdminSecretNames() (credential, initial string, err error) {
	credential, initial = getEnv(constants.EnvAdminCredentialSecretName), getEnv(constants.EnvInitialAdminSecretName)
	if credential == constants.EmptyString || initial == constants.EmptyString {
		return constants.EmptyString, constants.EmptyString, fmt.Errorf(string(constants.ErrAdminSecretNamesMissing),
			constants.EnvAdminCredentialSecretName, constants.EnvInitialAdminSecretName)
	}
	return credential, initial, nil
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
