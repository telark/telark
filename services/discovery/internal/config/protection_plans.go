package config

import (
	"fmt"
	"os"
	"strconv"

	"github.com/telark/telark/services/discovery/internal/constants"
)

func ProtectionPlansEnabled() (bool, error) {
	return featureFlag(constants.EnvProtectionPlansEnabled)
}

func RBACEnabled() (bool, error) {
	return featureFlag(constants.EnvRBACEnabled)
}

func featureFlag(key string) (bool, error) {
	enabled, err := strconv.ParseBool(os.Getenv(key))
	if err != nil {
		return false, fmt.Errorf(string(constants.ErrProtectionPlansFlagInvalid), key, err)
	}
	return enabled, nil
}
