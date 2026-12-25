package passkey

import (
	"maps"

	authdata "github.com/telark/telark/internal/api/auth"
	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/auth"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{
		Client: shared.New(base.Exporter),
	}
}

func (c *Client) withCredential(credentialID string) *shared.Client {
	return c.WithParams(map[string]string{constants.CredentialIDParam: credentialID})
}

func (c *Client) CreatePasskeyByUser(userID string, passkey *authdata.Passkey, stamp authdata.Stamp) *response.GenericResponse {
	mappedPayload := shared.MapToJSONPayload(passkey)
	headers := stamp.Headers()
	maps.Copy(headers, shared.UserHeaders(userID))
	return shared.ExecuteRequestWithHeaders(c.Client, base.Post,
		eps.CreateInternalPasskeyByUser,
		mappedPayload,
		headers,
	)
}

// Read fresh, like every authorization input: sign-in, approvals and an auth request decide on it, and a cached list
// would keep a revoked passkey, or one planted in Redis, for minutes.
func (c *Client) GetAllPasskeysByUser(userID string) ([]*authdata.Passkey, error) {
	headers := shared.UserHeaders(userID)
	headers[constants.HeaderCacheControl] = constants.CacheControlNoCache
	return shared.GetListWithHeaders[*authdata.Passkey](c.Client, eps.GetAllInternalPasskeysByUser, headers)
}

func (c *Client) GetPasskeyByUserAndCredentialID(userID string, credentialID string) (*authdata.Passkey, error) {
	return shared.GetWithHeaders[authdata.Passkey](
		c.withCredential(credentialID),
		eps.GetInternalPasskeyByUserAndCredentialID,
		shared.UserHeaders(userID),
	)
}

func (c *Client) PatchPasskeyByUserAndCredentialID(
	userID, credentialID string, body map[string]any,
) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(
		c.withCredential(credentialID), base.Patch, eps.PatchInternalPasskeyByUserAndCredentialID, body, shared.UserHeaders(userID),
	)
}

func (c *Client) DeletePasskeyByUserAndCredentialID(
	userID, credentialID string,
	forceLastDelete bool,
) *response.GenericResponse {
	body := map[string]any{}
	if forceLastDelete {
		body["forceLastDelete"] = true
	}
	return shared.ExecuteRequestWithHeaders(
		c.withCredential(credentialID), base.Delete,
		eps.DeleteInternalPasskeyByUserAndCredentialID,
		body,
		shared.UserHeaders(userID),
	)
}
