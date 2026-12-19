package category

import "github.com/telark/telark/internal/api/metadata/v1alpha1"

type categoryReference struct {
	resource v1alpha1.Metadata
	field    string
}
