package clients

import (
	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/classification/category"
	"github.com/telark/telark/internal/api/clients/categories"
	"github.com/telark/telark/internal/api/clients/shared"
	"github.com/telark/telark/services/discovery/internal/constants"
)

type CategoryClient struct {
	client *categories.Client
}

func NewCategoryClient() *CategoryClient {
	cfg := &shared.ClientConfig{Timeout: constants.CategoryReadTimeout}
	return &CategoryClient{client: shared.NewTyped[categories.Client](base.Exporter, cfg)}
}

func (c *CategoryClient) PlanEnvironmentRefs() ([]string, error) {
	items, err := guardedExporterGet(func() ([]category.Category, error) {
		return c.client.GetCategoriesByScope(category.ScopePlanEnvironments)
	})
	if err != nil {
		return nil, wrapExporter(err)
	}
	ids := make([]string, constants.DefaultInitValue, len(items))
	for i := range items {
		ids = append(ids, items[i].ID)
	}
	return ids, nil
}
