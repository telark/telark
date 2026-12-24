package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func ProtectionPlansEnabled() (bool, error) {
	return featureFlag(constants.EnvProtectionPlansEnabled)
}

func RBACEnabled() (bool, error) {
	return featureFlag(constants.EnvRBACEnabled)
}

func ReleasesEnabled() (bool, error) {
	return featureFlag(constants.EnvReleasesEnabled)
}

func ReleaseValuesStored() (bool, error) {
	return featureFlag(constants.EnvReleasesStoreValues)
}

func ReleaseHiding() (*releases.Hiding, error) {
	names, err := textList(constants.EnvReleasesHiddenNames)
	if err != nil {
		return nil, err
	}
	patterns, err := textList(constants.EnvReleasesHiddenPatterns)
	if err != nil {
		return nil, err
	}
	return releases.NewHiding(names, patterns)
}

// The error leaves out the cause, which can quote the list.
func textList(key string) ([]string, error) {
	var list []string
	if raw := os.Getenv(key); raw != constants.EmptyString && json.Unmarshal([]byte(raw), &list) != nil {
		return nil, fmt.Errorf(string(constants.ErrReleaseHidingInvalid), key)
	}
	return list, nil
}

func featureFlag(key string) (bool, error) {
	enabled, err := strconv.ParseBool(os.Getenv(key))
	if err != nil {
		return false, fmt.Errorf(string(constants.ErrProtectionPlansFlagInvalid), key, err)
	}
	return enabled, nil
}
