package protection

import "github.com/telark/telark/internal/data/plans"

type TemplatesResponse struct {
	Templates            []plans.Template `json:"templates"`
	EnforcementAvailable bool             `json:"enforcementAvailable"`
}
