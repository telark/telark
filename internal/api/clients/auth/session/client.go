package session

import (
	"net/url"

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

func (c *Client) withUser(userID string) *shared.Client {
	return c.WithParams(map[string]string{constants.UserIDParam: userID})
}

func listByUser(userID string) base.Endpoint {
	return shared.WithQuery(eps.GetAllSessionsByUser, url.Values{eps.QuerySessionUser: []string{userID}})
}

// Only the session name leaves this process: the raw token reaches neither a URL
// nor the exporter, which resolves the self session from the name in the header.
// What the caller presented is always hashed, so a session name, which its owner
// can read, never works as the token.
func selfHeaders(token string) map[string]string {
	return map[string]string{constants.HeaderSessionToken: authdata.SessionName(token)}
}

func (c *Client) CreateSessionByUser(userID string, session *authdata.Session, stamp authdata.Stamp) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.withUser(userID), base.Post, eps.CreateSessionByUser,
		shared.MapToJSONPayload(session), stamp.Headers())
}

func (c *Client) CreateAdminSession(req *AdminSessionRequest) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Post, eps.CreateAdminSession, req, nil)
}

func (c *Client) ChangeAdminPassword(change *AdminPasswordChange) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Update, eps.ChangeAdminPassword, change, nil)
}

func (c *Client) GetAllSessionsByUser(userID string) ([]*authdata.Session, error) {
	return shared.GetListTyped[*authdata.Session](c.Client, listByUser(userID))
}

// Session names, which DeleteSessionByToken takes.
func (c *Client) ListSessionRefsByUser(userID string) ([]string, error) {
	refs, err := shared.GetListTyped[sessionRef](c.Client, listByUser(userID))
	if err != nil {
		return nil, err
	}
	names := make([]string, constants.DefaultInitValue, len(refs))
	for _, ref := range refs {
		names = append(names, ref.Metadata.Name)
	}
	return names, nil
}

func (c *Client) GetSessionByToken(token string) (*authdata.Session, error) {
	headers := selfHeaders(token)
	headers[constants.HeaderCacheControl] = constants.CacheControlNoCache
	return shared.GetWithHeaders[authdata.Session](c.Client, eps.GetSelfSession, headers)
}

func (c *Client) PatchSessionByToken(token string, body map[string]any) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Patch, eps.PatchSelfSession, body, selfHeaders(token))
}

// Takes a token or a listed name: the deletion cascade removes a user's sessions by the names it listed.
func (c *Client) DeleteSessionByToken(ref string) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Delete, eps.DeleteSelfSession, nil,
		map[string]string{constants.HeaderSessionToken: authdata.SessionRef(ref)})
}

func (c *Client) DeleteSessionByName(name string) *response.GenericResponse {
	return c.WithParams(map[string]string{constants.NameParam: name}).Delete(eps.DeleteSessionByName)
}
