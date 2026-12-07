package config

import "github.com/telark/telark/internal/rest/base"

const (
	GetConfig   base.Endpoint = "config"
	PatchConfig base.Endpoint = "config"
	// The cluster view key has a route of its own, so its one writer can change nothing else.
	PatchCluster base.Endpoint = "config/cluster"
)
