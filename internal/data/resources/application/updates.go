package application

// One update discovery queues for its own consumer, kept in UpdatesStream's UpdateField signed as a whole (x-ware
// SignRedisEntry, bound to UpdatesStream), so it applies nothing a Redis writer planted.
type UpdateEvent struct {
	Name string         `json:"name"`
	Spec map[string]any `json:"spec"`
}

// An applied entry is deleted, so the length is the backlog: the bound only drops the oldest while no replica applies them.
const (
	UpdatesStream             = "apps:updates"
	UpdatesStreamMaxLen int64 = 5000
	UpdatesGroup              = "discovery"
	UpdateField               = "update"
)
