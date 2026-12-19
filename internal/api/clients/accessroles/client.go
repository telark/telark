package accessroles

import (
	"github.com/telark/telark/internal/api/base"
	cleanupclient "github.com/telark/telark/internal/api/clients/cleanup"
	"github.com/telark/telark/internal/api/clients/shared"
	eps "github.com/telark/telark/internal/api/endpoints/accessroles"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	roleresource "github.com/telark/telark/internal/api/resources/role"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
	cleanupclient.Finalizers
}

func NewClient() *Client {
	client := shared.New(base.Exporter)
	return &Client{Client: client, Finalizers: cleanupclient.NewFinalizers(client, v1alpha1.PluralAccessRoles)}
}

func (c *Client) CreateAccessRole(role *roleresource.AccessRole) *response.GenericResponse {
	return c.Create(eps.CreateAccessRole, role)
}

func (c *Client) GetAccessRoleByID(id string) (*roleresource.AccessRole, error) {
	return shared.GetTypedNoCache[roleresource.AccessRole](c.ByID(id), eps.GetAccessRoleByID)
}

func (c *Client) GetAllAccessRoles() ([]*roleresource.AccessRole, error) {
	return shared.GetListTyped[*roleresource.AccessRole](c.Client, eps.GetAllAccessRoles)
}

func (c *Client) PatchAccessRoleByID(id string, body map[string]any) *response.GenericResponse {
	return c.ByID(id).Update(eps.PatchAccessRoleByID, body)
}

func (c *Client) DeleteAccessRoleByID(id string) *response.GenericResponse {
	return c.ByID(id).Delete(eps.DeleteAccessRoleByID)
}
