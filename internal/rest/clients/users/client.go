package users

import (
	"fmt"
	"net/url"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/finalizers"
	resourcesshared "github.com/telark/telark/internal/data/resources/shared"
	userresource "github.com/telark/telark/internal/data/resources/user"
	"github.com/telark/telark/internal/rest/base"
	cleanupclient "github.com/telark/telark/internal/rest/clients/cleanup"
	"github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/internal/rest/constants"
	eps "github.com/telark/telark/internal/rest/endpoints/users"
	"github.com/telark/telark/internal/rest/response"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{
		Client: shared.New(base.Exporter),
	}
}

func (c *Client) CreateUser(user *userresource.User) *response.GenericResponse {
	return c.Create(eps.CreateUser, user)
}

func (c *Client) GetUserByID(id string) (*userresource.User, error) {
	byID := c.WithParams(map[string]string{constants.IDParam: id})
	return shared.GetTypedNoCache[userresource.User](byID, eps.GetUserByID)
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
	byID := c.WithParams(map[string]string{constants.IDParam: id})
	return byID.Update(eps.PatchUserByID, body)
}

// A patch that ends a ceremony on the account, such as the identity of a passkey it registered.
func (c *Client) PatchUserByIDStamped(id string, body map[string]any, stamp authdata.Stamp) *response.GenericResponse {
	byID := c.WithParams(map[string]string{constants.IDParam: id})
	return shared.ExecuteRequestWithHeaders(byID, base.Patch, eps.PatchUserByID, body, stamp.Headers())
}

func (c *Client) DeleteUserByID(id string) *response.GenericResponse {
	byID := c.WithParams(map[string]string{constants.IDParam: id})
	return byID.Delete(eps.DeleteUserByID)
}

func (c *Client) GetCleanupViewByID(id string) (*resourcesshared.CleanupView, error) {
	return cleanupclient.GetCleanupViewByID(c.Client, finalizers.ResourceTypeUsers, id)
}

func (c *Client) ListCleanupViews() ([]*resourcesshared.CleanupView, error) {
	return cleanupclient.ListCleanupViews(c.Client, finalizers.ResourceTypeUsers)
}

func (c *Client) AddFinalizer(id, name string) *response.GenericResponse {
	return cleanupclient.AddFinalizer(c.Client, finalizers.ResourceTypeUsers, id, name)
}

func (c *Client) RemoveFinalizer(id, name string) *response.GenericResponse {
	return cleanupclient.RemoveFinalizer(c.Client, finalizers.ResourceTypeUsers, id, name)
}
