package protection

import "github.com/telark/telark/internal/api/plans"

type TemplatesResponse struct {
	Templates            []plans.Template `json:"templates"`
	EnforcementAvailable bool             `json:"enforcementAvailable"`
}
