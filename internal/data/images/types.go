package images

// Timestamps are unix seconds. A record is display and insight data, never an authorization input.
type (
	ContainerImage struct {
		Container  string       `json:"container"`
		Init       bool         `json:"init"`
		Image      string       `json:"image"`
		Repository string       `json:"repository"`
		Tag        string       `json:"tag"`
		Digest     string       `json:"digest"`
		Local      bool         `json:"local"`
		Digests    []DigestPods `json:"digests"`
		PrevDigest string       `json:"prevDigest,omitempty"`
		ChangedAt  int64        `json:"changedAt,omitempty"`
		TagMovedAt int64        `json:"tagMovedAt,omitempty"`
		Pods       int          `json:"pods"`
		Restarts   int          `json:"restarts"`
		OOMKills   int          `json:"oomKills"`
		FirstSeen  int64        `json:"firstSeen"`
		LastSeen   int64        `json:"lastSeen"`
		Newer      *Newer       `json:"newer,omitempty"`
	}

	DigestPods struct {
		Digest string `json:"digest"`
		Pods   int    `json:"pods"`
	}

	// Only a tag and a count, so a card never names another namespace's workload.
	Newer struct {
		Tag       string `json:"tag"`
		Workloads int    `json:"workloads"`
	}

	Version struct {
		Digest         string        `json:"digest"`
		Local          bool          `json:"local"`
		Tags           []string      `json:"tags"`
		TagMoved       bool          `json:"tagMoved"`
		FirstSeen      int64         `json:"firstSeen"`
		LastSeen       int64         `json:"lastSeen"`
		Pods           int           `json:"pods"`
		Restarts       int           `json:"restarts"`
		OOMKills       int           `json:"oomKills"`
		Workloads      []WorkloadRef `json:"workloads"`
		WorkloadsTotal int           `json:"workloadsTotal"`
	}

	WorkloadRef struct {
		Namespace string `json:"namespace"`
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		Container string `json:"container"`
		Init      bool   `json:"init"`
	}

	RepositorySummary struct {
		Repository    string   `json:"repository"`
		Versions      int      `json:"versions"`
		Workloads     int      `json:"workloads"`
		Pods          int      `json:"pods"`
		Namespaces    []string `json:"namespaces"`
		Tags          []string `json:"tags"`
		Restarts      int      `json:"restarts"`
		OOMKills      int      `json:"oomKills"`
		TagMoved      bool     `json:"tagMoved"`
		Local         bool     `json:"local"`
		LastChangedAt int64    `json:"lastChangedAt"`
		LastSeen      int64    `json:"lastSeen"`
	}

	DigestEvent struct {
		At        int64  `json:"at"`
		Namespace string `json:"namespace"`
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		Container string `json:"container"`
		Tag       string `json:"tag"`
		From      string `json:"from"`
		To        string `json:"to"`
		TagMoved  bool   `json:"tagMoved"`
	}

	// A hash, one field each, so the analyzer reads lastPassAt with one HGET.
	Meta struct {
		LastPassAt int64 `redis:"lastPassAt"`
		Pods       int   `redis:"pods"`
		Containers int   `redis:"containers"`
		Unresolved int   `redis:"unresolved"`
		DurationMs int64 `redis:"durationMs"`
		Complete   bool  `redis:"complete"`
		Truncated  bool  `redis:"truncated"`
		// The mark of the excluded namespaces the pass left out: a reader with another list waits for the next pass.
		Excluded string `redis:"excluded"`
	}
)
