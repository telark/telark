package insights

const (
	TriggerManual   = "manual"
	TriggerIncident = "incident"
	TriggerRecovery = "recovery"
)

type Job struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Trigger    string `json:"trigger"`
	Generation int    `json:"generation"`
}
