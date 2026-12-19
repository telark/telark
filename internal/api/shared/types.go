package shared

type (
	ConditionStatus string
	Condition       struct {
		Type               string          `json:"type"`
		Status             ConditionStatus `json:"status"`
		Reason             string          `json:"reason,omitempty"`
		Message            string          `json:"message,omitempty"`
		LastTransitionTime string          `json:"lastTransitionTime,omitempty"`
		ObservedGeneration int64           `json:"observedGeneration,omitempty"`
	}
)
