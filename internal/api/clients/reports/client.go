package reports

import (
	"encoding/json"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	eps "github.com/telark/telark/internal/api/endpoints/reports"
	"github.com/telark/telark/internal/api/response"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{Client: shared.New(base.Exporter)}
}

func (c *Client) CreatePlanReport(req eps.CreatePlanReportRequest) *response.GenericResponse {
	return c.Create(eps.CreatePlanReport, req)
}

// PutLedger sends the caller's bytes verbatim: the ledger never goes through the reflection mapper.
func (c *Client) PutLedger(planID string, ledger json.RawMessage) *response.GenericResponse {
	return shared.ExecuteRequestWithHeaders(c.ByID(planID), base.Update, eps.PutPlanReportLedger, ledger, nil)
}

func (c *Client) GetLedger(planID string) (json.RawMessage, error) {
	ledger, err := shared.GetTyped[json.RawMessage](c.ByID(planID), eps.GetPlanReportLedger)
	if err != nil {
		return nil, err
	}
	return *ledger, nil
}
