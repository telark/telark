package images

import "github.com/telark/telark/internal/data/resources/telarkconfig"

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
		// The names of the pull secrets its pods carry, never their contents.
		PullSecrets []string `json:"pullSecrets,omitempty"`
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
		Usage          *VersionUsage `json:"usage,omitempty"`
		// The applications that own a workload running it, capped; ApplicationsTotal counts them all.
		Applications      []AppRef `json:"applications,omitempty"`
		ApplicationsTotal int      `json:"applicationsTotal,omitempty"`
	}

	// Live usage at the last pass, from metrics-server: per container, the average of the ones it reported, against
	// the average request and limit of those that set one (0 when none does).
	VersionUsage struct {
		Containers int       `json:"containers"`
		Used       Resources `json:"used"`
		Requests   Resources `json:"requests"`
		Limits     Resources `json:"limits"`
	}

	Resources struct {
		CPUMillis   int64 `json:"cpuMillis"`
		MemoryBytes int64 `json:"memoryBytes"`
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
		// The applications that own a workload running it, capped; ApplicationsTotal counts them all.
		Applications      []AppRef `json:"applications,omitempty"`
		ApplicationsTotal int      `json:"applicationsTotal,omitempty"`
		// The lowest score of its versions, added on read; absent until a version has enough samples.
		Health  *Health `json:"health,omitempty"`
		Running int     `json:"running"`
		// Only when every version's tag orders them: the newest running tag, and from the newest running version to the
		// oldest, whether each runs (its length less one is how many the oldest trails).
		NewestTag string `json:"newestTag,omitempty"`
		Lineup    []bool `json:"lineup,omitempty"`
		// When the oldest running version was built, from the registry, or when it was first seen until that is read.
		OldestSince int64         `json:"oldestSince,omitempty"`
		Usage       *VersionUsage `json:"usage,omitempty"`
		PullSecrets []string      `json:"pullSecrets,omitempty"`
		// Derived from the name on read, never stored.
		RegistryURL string `json:"registryUrl,omitempty"`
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

	// What the registry reader read of one version; State says why the rest is empty.
	RegistryMeta struct {
		State     string `json:"state"`
		CheckedAt int64  `json:"checkedAt"`
		Created   int64  `json:"created,omitempty"`
		SizeBytes int64  `json:"sizeBytes,omitempty"`
		OS        string `json:"os,omitempty"`
		Arch      string `json:"arch,omitempty"`
		Source    string `json:"source,omitempty"`
		Revision  string `json:"revision,omitempty"`
		Authors   string `json:"authors,omitempty"`
	}

	// Whether the reader could read the referenced Secret, never what it holds.
	RegistryAccess struct {
		State     string `json:"state"`
		Namespace string `json:"namespace,omitempty"`
		Name      string `json:"name,omitempty"`
		CheckedAt int64  `json:"checkedAt,omitempty"`
	}

	RegistryImage struct {
		Repository string `json:"repository"`
		Digest     string `json:"digest"`
	}

	RegistryWork struct {
		Secret *telarkconfig.SecretRef `json:"secret,omitempty"`
		Images []RegistryImage         `json:"images"`
	}

	RegistryResult struct {
		RegistryImage
		Meta RegistryMeta `json:"meta"`
	}

	RegistryReport struct {
		Access  RegistryAccess   `json:"access"`
		Results []RegistryResult `json:"results"`
	}

	AppRef struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
	}

	// A 0-100 score of how a version ran over the last day, with the codes of what lowered it, worst first.
	Health struct {
		Score   int      `json:"score"`
		Reasons []string `json:"reasons"`
		At      int64    `json:"at"`
		// The day's median of the hourly averages and p95 of the hourly p95s, per replica.
		CPU    *Spread `json:"cpu,omitempty"`
		Memory *Spread `json:"memory,omitempty"`
	}

	Spread struct {
		Median float64 `json:"median"`
		P95    float64 `json:"p95"`
	}
)
