package config

import (
	"github.com/telark/telark/services/discovery/internal/constants"
)

type ScopeDefinition struct {
	Name       string
	Namespaced bool
}

var snapshotScopes = []ScopeDefinition{
	{Name: constants.DefaultSnapshotScopeDirectory, Namespaced: true},
}

func DefaultSnapshotScope() string {
	return snapshotScopes[constants.DefaultInitValue].Name
}
