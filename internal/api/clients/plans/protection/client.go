package protection

import (
	"net/url"
	"strconv"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	eps "github.com/telark/telark/internal/api/endpoints/plans"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{Client: shared.New(base.Exporter)}
}

func (c *Client) Create(userID string, req eps.CreateProtectionPlanRequest) *response.GenericResponse {
	mappedPayload := shared.MapToJSONPayload(req)
	return shared.ExecuteRequestWithHeaders(
		c.Client, base.Post, eps.CreateProtectionPlan, mappedPayload, shared.UserHeaders(userID),
	)
}

func (c *Client) Get(id string) (*plans.ProtectionPlan, error) {
	return shared.GetTyped[plans.ProtectionPlan](c.ByID(id), eps.GetProtectionPlanByID)
}

func (c *Client) List() ([]plans.ProtectionPlan, error) {
	return shared.GetListTyped[plans.ProtectionPlan](c.Client, eps.ListProtectionPlans)
}

func (c *Client) Patch(userID, id string, req eps.PatchProtectionPlanRequest) *response.GenericResponse {
	mappedPayload := shared.MapToJSONPayload(req)
	return shared.ExecuteRequestWithHeaders(
		c.ByID(id), base.Patch, eps.PatchProtectionPlanByID, mappedPayload, shared.UserHeaders(userID),
	)
}

// PatchRaw sends a JSON merge patch using a caller-supplied body. nil map entries serialize as JSON null,
// allowing nullable fields like terminatedAt/terminatedBy/reason to be cleared on the underlying CRD.
func (c *Client) PatchRaw(userID, id string, body map[string]any) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(
		c.ByID(id), base.Patch, eps.PatchProtectionPlanByID, body, shared.UserHeaders(userID),
	)
}

func (c *Client) Delete(id string, keepReports bool) *response.GenericResponse {
	endpoint := eps.DeleteProtectionPlanByID
	if keepReports {
		endpoint = shared.WithQuery(endpoint, url.Values{eps.QueryKeepReports: []string{strconv.FormatBool(keepReports)}})
	}
	return c.ByID(id).Delete(endpoint)
}
