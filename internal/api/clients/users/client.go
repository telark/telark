package users

import (
	"fmt"
	"net/url"

	authdata "github.com/telark/telark/internal/api/auth"
	"github.com/telark/telark/internal/api/base"
	cleanupclient "github.com/telark/telark/internal/api/clients/cleanup"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/users"
	"github.com/telark/telark/internal/api/metadata/v1alpha1"
	userresource "github.com/telark/telark/internal/api/resources/user"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
	cleanupclient.Finalizers
}

func NewClient() *Client {
	client := shared.New(base.Exporter)
	return &Client{Client: client, Finalizers: cleanupclient.NewFinalizers(client, v1alpha1.PluralUsers)}
}

func (c *Client) CreateUser(user *userresource.User) *response.GenericResponse {
	return c.Create(eps.CreateUser, user)
}

func (c *Client) GetUserByID(id string) (*userresource.User, error) {
	return shared.GetTypedNoCache[userresource.User](c.ByID(id), eps.GetUserByID)
}

func (c *Client) GetUserByUsername(username string) (*userresource.User, error) {
	params := map[string]string{constants.UsernameParam: username}
	return shared.GetTyped[userresource.User](c.WithParams(params), eps.GetUserByUsername)
}

// Logins pick the account by email; the exporter's cached copy is keyed by the
// typed address, which a user write does not invalidate.
func (c *Client) GetUserByEmail(email string) (*userresource.User, error) {
	params := map[string]string{constants.EmailParam: email}
	return shared.GetTypedNoCache[userresource.User](c.WithParams(params), eps.GetUserByEmail)
}

func (c *Client) GetUserByIdentity(provider, issuer, subject string) (*userresource.User, error) {
	ep := base.Endpoint(fmt.Sprintf("%s?provider=%s&issuer=%s&subject=%s",
		eps.GetUserByIdentity,
		url.QueryEscape(provider),
		url.QueryEscape(issuer),
		url.QueryEscape(subject),
	))
	return shared.GetTyped[userresource.User](c.Client, ep)
}

// Callers check existence and uniqueness against the list, so a cached copy would still hold a user deleted since.
func (c *Client) GetAllUsers() ([]*userresource.User, error) {
	return shared.GetListWithHeaders[*userresource.User](c.Client, eps.GetAllUsers, map[string]string{
		constants.HeaderCacheControl: constants.CacheControlNoCache,
	})
}

func (c *Client) PatchUserByID(id string, body map[string]any) *response.GenericResponse {
	return c.ByID(id).Update(eps.PatchUserByID, body)
}

// A patch that ends a ceremony on the account, such as the identity of a passkey it registered.
func (c *Client) PatchUserByIDStamped(id string, body map[string]any, stamp authdata.Stamp) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.ByID(id), base.Patch, eps.PatchUserByID, body, stamp.Headers())
}

func (c *Client) DeleteUserByID(id string) *response.GenericResponse {
	return c.ByID(id).Delete(eps.DeleteUserByID)
}
