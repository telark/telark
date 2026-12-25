package categories

import (
	"net/url"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/classification/category"
	"github.com/telark/telark/internal/api/clients/shared"
	eps "github.com/telark/telark/internal/api/endpoints/categories"
)

type Client struct {
	*shared.Client
}

func NewClient() *Client {
	return &Client{Client: shared.New(base.Exporter)}
}

func (c *Client) GetCategoriesByScope(scope string) ([]category.Category, error) {
	ep := shared.WithQuery(eps.GetAllCategories, url.Values{eps.QueryScope: []string{scope}})
	return shared.GetListTyped[category.Category](c.Client, ep)
}
