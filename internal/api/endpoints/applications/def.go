package applications

import "github.com/telark/telark/internal/api/base"

const (
	applicationByName base.Endpoint = "applications/{name}"

	CreateApplication       base.Endpoint = "applications"
	GetAllApplications      base.Endpoint = "applications"
	GetApplicationByName    base.Endpoint = applicationByName
	PatchApplicationByName  base.Endpoint = applicationByName
	DeleteApplicationByName base.Endpoint = applicationByName
	ResetApplication        base.Endpoint = "applications/{name}/reset"
	DiscoveryStatus         base.Endpoint = "discovery/status"
)
