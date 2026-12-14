package applications

import "github.com/telark/telark/internal/rest/base"

const (
	applicationByName base.Endpoint = "applications/{name}"

	CreateApplication       base.Endpoint = "applications"
	GetAllApplications      base.Endpoint = "applications"
	GetApplicationByName    base.Endpoint = applicationByName
	PatchApplicationByName  base.Endpoint = applicationByName
	DeleteApplicationByName base.Endpoint = applicationByName
	SyncApplication         base.Endpoint = "applications/{name}/sync"
	ResetApplication        base.Endpoint = "applications/{name}/reset"
	DiscoveryStatus         base.Endpoint = "discovery/status"

	GetRollbacks    base.Endpoint = "applications/{name}/rollbacks"
	GetRollback     base.Endpoint = "applications/{name}/rollbacks/{rollbackId}"
	TriggerRollback base.Endpoint = "applications/{name}/rollbacks"
	AbortRollback   base.Endpoint = "applications/{name}/rollbacks/{rollbackId}/abort"
)
