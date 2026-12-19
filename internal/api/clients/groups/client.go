package groups

import (
	"github.com/telark/telark/internal/api/base"
	cleanupclient "github.com/telark/telark/internal/api/clients/cleanup"
	"github.com/telark/telark/internal/api/clients/shared"
	eps "github.com/telark/telark/internal/api/endpoints/groups"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	groupresource "github.com/telark/telark/internal/api/resources/group"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
	cleanupclient.Finalizers
}

func NewClient() *Client {
	client := shared.New(base.Exporter)
	return &Client{Client: client, Finalizers: cleanupclient.NewFinalizers(client, v1alpha1.PluralGroups)}
}

func (c *Client) CreateGroup(group *groupresource.Group) *response.GenericResponse {
	return c.Create(eps.CreateGroup, group)
}

func (c *Client) GetGroupByID(id string) (*groupresource.Group, error) {
	return shared.GetTypedNoCache[groupresource.Group](c.ByID(id), eps.GetGroupByID)
}

func (c *Client) GetAllGroups() ([]*groupresource.Group, error) {
	return shared.GetListTyped[*groupresource.Group](c.Client, eps.GetAllGroups)
}

func (c *Client) PatchGroupByID(id string, body map[string]any) *response.GenericResponse {
	return c.ByID(id).Update(eps.PatchGroupByID, body)
}

func (c *Client) DeleteGroupByID(id string) *response.GenericResponse {
	return c.ByID(id).Delete(eps.DeleteGroupByID)
}
