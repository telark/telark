package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/internal/rest/base"
	"github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/internal/rest/constants"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/internal/rest/response"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{Client: shared.New(base.Exporter)}
}

func (c *Client) Status() (*telarkconfig.BootstrapStatus, error) {
	return shared.GetTypedNoCache[telarkconfig.BootstrapStatus](c.Client, eps.GetBootstrap)
}

func (c *Client) Open(email, authRequest string) *response.GenericResponse {
	body := eps.OpenBody{Email: email, AuthRequest: authRequest}
	return shared.ExecuteRequestWithHeaders(c.Client, base.Post, eps.OpenRequest, body, nil)
}

// With the assertion the pinned account approved with, which the exporter verifies itself.
func (c *Client) Approve(id string, assertion []byte) *response.GenericResponse {
	return c.post(id, eps.ApproveRequest, eps.ApproveBody{Assertion: assertion})
}

func (c *Client) Cancel(id, reason string) *response.GenericResponse {
	return c.post(id, eps.CancelRequest, eps.CancelBody{Reason: reason})
}

func (c *Client) Complete(id string, body eps.CompleteBody) *response.GenericResponse {
	return c.post(id, eps.CompleteRequest, body)
}

func (c *Client) post(id string, endpoint base.Endpoint, body any) *response.GenericResponse {
	byID := c.WithParams(map[string]string{constants.IDParam: id})
	return shared.ExecuteRequestWithHeaders(byID, base.Post, endpoint, body, nil)
}

// Freezes the pinned account for the run of requestID. The answer names the freeze by its generation.
func (c *Client) Freeze(requestID string) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Post, eps.Freeze, eps.FreezeBody{RequestID: requestID}, nil)
}

// Extends the freeze generation names, and with linkDigest lets that link's registration through for the window.
func (c *Client) ExtendFreeze(generation int64, linkDigest string, window time.Duration) *response.GenericResponse {
	body := eps.FreezeBody{Generation: generation, LinkDigest: linkDigest, WindowSeconds: int(window / time.Second)}
	return shared.ExecuteRequestWithHeaders(c.Client, base.Patch, eps.Freeze, body, nil)
}

func (c *Client) Thaw(generation int64) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Delete, eps.Freeze, eps.FreezeBody{Generation: generation}, nil)
}

// Runs the reset the AuthRequest named authRequest asks for.
func (c *Client) Reset(authRequest string) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Post, eps.ResetAccount, eps.ResetBody{AuthRequest: authRequest}, nil)
}

// Adds the passkey an anchored one signed for, with the stamp of the ceremony that registered it.
func (c *Client) AddPasskey(body eps.AddPasskeyBody, stamp authdata.Stamp) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.Client, base.Post, eps.AddPasskey, body, stamp.Headers())
}

// The request a 200 answered with; any other answer is an error carrying the exporter's status and message.
func Result(resp *response.GenericResponse) (*eps.RequestResult, error) {
	return answer[eps.RequestResult](resp)
}

// The freeze a 200 answered with, like Result.
func FreezeResult(resp *response.GenericResponse) (*eps.FreezeResult, error) {
	return answer[eps.FreezeResult](resp)
}

func answer[T any](resp *response.GenericResponse) (*T, error) {
	if resp.Status != http.StatusOK {
		return nil, fmt.Errorf(string(constants.ErrUnexpectedStatus), resp.Status, resp.Message)
	}
	raw, err := json.Marshal(resp.Data)
	if err != nil {
		return nil, err
	}
	var result T
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
