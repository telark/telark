package shared

import "time"

const (
	DefaultNamespace  = "telark"
	EnvPodNamespace   = "POD_NAMESPACE"
	DefaultTimeFormat = time.RFC3339
	DefaultCPU        = "N/A"
	DefaultMemory     = "N/A"

	ConditionTrue  ConditionStatus = "True"
	ConditionFalse ConditionStatus = "False"
)
