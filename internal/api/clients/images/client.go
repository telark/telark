package images

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/internal/api/constants"
	eps "github.com/telark/telark/internal/api/endpoints/images"
	imagedata "github.com/telark/telark/internal/api/images"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{Client: shared.New(base.Discovery)}
}

func (c *Client) RegistryWork() (*imagedata.RegistryWork, error) {
	return shared.GetTyped[imagedata.RegistryWork](c.Client, eps.RegistryWork)
}

// RegistryPulls answers which of the repositories the scanner waits for may get a pull token.
func (c *Client) RegistryPulls(repositories []string) (*imagedata.ScanPulls, error) {
	ep := shared.WithQuery(eps.RegistryPulls, url.Values{imagedata.RepositoryParam: repositories})
	return shared.GetTyped[imagedata.ScanPulls](c.Client, ep)
}

func (c *Client) ReportRegistry(report *imagedata.RegistryReport) error {
	// Create's reflection mapper nests the embedded RegistryImage under "", so the report goes out as plain JSON.
	// A report holds only strings, numbers and maps of strings, so it always marshals.
	body, _ := json.Marshal(report)
	resp := c.CreateJSON(eps.RegistryResults, body)
	if resp.Status != http.StatusOK {
		return fmt.Errorf(string(constants.ErrRegistryReportFailed), resp.Message)
	}
	return nil
}
