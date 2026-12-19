package shared

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/response"
)

func New(service base.Service) *Client {
	return NewWithConfig(service, &ClientConfig{Timeout: constants.DefaultTimeout * time.Second})
}

func NewWithConfig(service base.Service, config *ClientConfig) *Client {
	return &Client{
		httpClient: &http.Client{Timeout: config.Timeout, CheckRedirect: refuseRedirect},
		service:    service,
		config:     config,
	}
}

func NewTyped[T ~struct{ *Client }](service base.Service, cfg *ClientConfig) *T {
	typed := T(struct{ *Client }{NewWithConfig(service, cfg)})
	return &typed
}

// A redirect would replay the service token against a path the caller never chose.
func refuseRedirect(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func (c *Client) executeRequestWithError(method base.Method, endpoint base.Endpoint) (*response.GenericResponse, error) {
	result, err := doHTTPRequest(c, method, endpoint, nil, nil)
	if err != nil {
		return nil, err
	}

	apiResponse := response.ReadAndParseGenericResponse(result)
	if apiResponse.Status != http.StatusOK {
		return nil, fmt.Errorf(
			string(constants.ErrUnexpectedStatus),
			apiResponse.Status,
			apiResponse.Message,
		)
	}

	return apiResponse, nil
}

func (c *Client) Create(endpoint base.Endpoint, resource any) *response.GenericResponse {
	mappedPayload := MapToJSONPayload(resource)
	return ExecuteRequestWithHeaders(c, base.Post, endpoint, mappedPayload, nil)
}

// CreateJSON posts the caller's bytes verbatim, bypassing the reflection mapper.
func (c *Client) CreateJSON(endpoint base.Endpoint, body json.RawMessage) *response.GenericResponse {
	return ExecuteRequestWithHeaders(c, base.Post, endpoint, body, nil)
}

func (c *Client) Update(
	endpoint base.Endpoint,
	body map[string]any,
) *response.GenericResponse {
	return ExecuteRequestWithHeaders(c, base.Patch, endpoint, body, nil)
}

func (c *Client) Get(endpoint base.Endpoint) (*response.GenericResponse, error) {
	return c.executeRequestWithError(base.Get, endpoint)
}

func (c *Client) Post(endpoint base.Endpoint) (*response.GenericResponse, error) {
	return c.executeRequestWithError(base.Post, endpoint)
}

func (c *Client) Delete(endpoint base.Endpoint) *response.GenericResponse {
	return ExecuteRequestWithHeaders(c, base.Delete, endpoint, nil, nil)
}

func GetTyped[T any](client *Client, endpoint base.Endpoint) (*T, error) {
	return GetWithHeaders[T](client, endpoint, nil)
}

func GetListTyped[T any](client *Client, endpoint base.Endpoint) ([]T, error) {
	return GetListWithHeaders[T](client, endpoint, nil)
}

func (c *Client) GetHTTPClient() *http.Client {
	return c.httpClient
}
