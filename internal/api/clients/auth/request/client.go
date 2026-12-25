package request

import (
	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/auth"
	"github.com/telark/telark/internal/api/resources/authrequest"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{Client: shared.New(base.Exporter)}
}

// Read fresh: a cached list would hand a finished request to the next run.
func (c *Client) Pending() ([]authrequest.AuthRequest, error) {
	headers := map[string]string{constants.HeaderCacheControl: constants.CacheControlNoCache}
	return shared.GetListWithHeaders[authrequest.AuthRequest](c.Client, eps.GetPendingAuthRequests, headers)
}

func (c *Client) SetStatus(id string, status authrequest.Status) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.ByID(id), base.Patch, eps.PatchAuthRequestStatus, status, nil)
}
