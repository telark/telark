package groups

import "github.com/telark/telark/internal/rest/base"

const (
	groupByID base.Endpoint = "groups/{id}"

	CreateGroup     base.Endpoint = "groups"
	GetAllGroups    base.Endpoint = "groups"
	GetGroupByID    base.Endpoint = groupByID
	PatchGroupByID  base.Endpoint = groupByID
	DeleteGroupByID base.Endpoint = groupByID
)
