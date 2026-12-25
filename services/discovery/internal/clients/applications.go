package clients

import (
	"time"

	"github.com/telark/telark/internal/api/base"
	applicationsclient "github.com/telark/telark/internal/api/clients/applications"
	"github.com/telark/telark/internal/api/clients/shared"
	appresource "github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/discovery/internal/constants"
)

const (
	storedApplicationTimeout = 3 * time.Second
	// A full list at 1000 apps is several MB behind a cache rebuild; the
	// single-GET budget above aborted every auto-cleanup cycle at that size.
	listApplicationsTimeout = 30 * time.Second
	// The whole spec of a large application, written to its CR.
	applyUpdateTimeout = 30 * time.Second
)

type ExporterClient struct {
	client     *applicationsclient.Client
	listClient *applicationsclient.Client
}

func NewExporterClient() *ExporterClient {
	return &ExporterClient{
		client:     shared.NewTyped[applicationsclient.Client](base.Exporter, &shared.ClientConfig{Timeout: storedApplicationTimeout}),
		listClient: shared.NewTyped[applicationsclient.Client](base.Exporter, &shared.ClientConfig{Timeout: listApplicationsTimeout}),
	}
}

func NewApplicationUpdateClient() *ExporterClient {
	return &ExporterClient{client: shared.NewTyped[applicationsclient.Client](base.Exporter, &shared.ClientConfig{Timeout: applyUpdateTimeout})}
}

func (c *ExporterClient) CreateApplication(app *appresource.Application) *response.GenericResponse {
	return guardedResponse(func() *response.GenericResponse {
		return c.client.CreateApplication(app)
	})
}

func (c *ExporterClient) GetApplicationByName(name string) (*appresource.Application, error) {
	return guardedExporterGet(func() (*appresource.Application, error) {
		return c.client.GetApplicationByName(name)
	})
}

func (c *ExporterClient) GetApplicationByNameFresh(name string) (*appresource.Application, error) {
	return guardedExporterGet(func() (*appresource.Application, error) {
		return c.client.GetApplicationByNameFresh(name)
	})
}

func (c *ExporterClient) GetAllApplications() ([]*appresource.Application, error) {
	return guardedExporterGet(c.listClient.GetAllApplications)
}

func (c *ExporterClient) PatchApplicationByName(name string, body map[string]any) *response.GenericResponse {
	return guardedResponse(func() *response.GenericResponse {
		return c.client.PatchApplicationByName(name, body)
	})
}

func (c *ExporterClient) DeleteApplicationByName(name string) *response.GenericResponse {
	return guardedResponse(func() *response.GenericResponse {
		return c.client.DeleteApplicationByName(name)
	})
}

func (c *ExporterClient) PatchApplicationByNameOrError(name string, body map[string]any) error {
	return guardedStatusError(constants.ErrPatchApplicationFailed, func() *response.GenericResponse {
		return c.client.PatchApplicationByName(name, body)
	})
}
