package accessroles

import "github.com/telark/telark/internal/rest/base"

const (
	accessRoleByID       base.Endpoint = "accessroles/{id}"
	CreateAccessRole     base.Endpoint = "accessroles"
	GetAllAccessRoles    base.Endpoint = "accessroles"
	GetAccessRoleByID    base.Endpoint = accessRoleByID
	PatchAccessRoleByID  base.Endpoint = accessRoleByID
	DeleteAccessRoleByID base.Endpoint = accessRoleByID
)
