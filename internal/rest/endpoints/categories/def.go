package categories

import "github.com/telark/telark/internal/rest/base"

const (
	categoryByID base.Endpoint = "categories/{id}"

	CreateCategory     base.Endpoint = "categories"
	GetAllCategories   base.Endpoint = "categories"
	GetCategoryByID    base.Endpoint = categoryByID
	PatchCategoryByID  base.Endpoint = categoryByID
	DeleteCategoryByID base.Endpoint = categoryByID

	QueryScope = "scope"
)
