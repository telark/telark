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
		// Added on read while the scanner is deployed, never stored.
		Scan *ScanRollup `json:"scan,omitempty"`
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

	ScanCounts struct {
		Critical int `json:"critical"`
		High     int `json:"high"`
		Medium   int `json:"medium"`
		Low      int `json:"low"`
		Unknown  int `json:"unknown"`
	}

	ScanTotals struct {
		Total   int        `json:"total"`
		Counts  ScanCounts `json:"counts"`
		Fixable ScanCounts `json:"fixable"`
		// Disclosed after the version's first scan, and when the last of them appeared.
		New   ScanCounts `json:"new"`
		NewAt int64      `json:"newAt,omitempty"`
	}

	// Findings is set only when State is scanned: a failed or unsupported version has no totals, never zero ones.
	ScanSummary struct {
		Repository string `json:"repository"`
		State      string `json:"state"`
		Reason     string `json:"reason,omitempty"`
		OS         string `json:"os,omitempty"`
		// The distribution stopped its security updates, so the findings may be incomplete.
		OSEndOfLife    bool        `json:"osEndOfLife,omitempty"`
		FirstScannedAt int64       `json:"firstScannedAt,omitempty"`
		ScannedAt      int64       `json:"scannedAt"`
		DBUpdatedAt    int64       `json:"dbUpdatedAt,omitempty"`
		Findings       *ScanTotals `json:"findings,omitempty"`
	}

	// A hash. DBState is ok, or the reason the last refresh failed; DBUpdatedAt is 0 until a database was downloaded.
	ScanMeta struct {
		Engine      string `json:"engine" redis:"engine"`
		DBState     string `json:"dbState" redis:"dbState"`
		DBUpdatedAt int64  `json:"dbUpdatedAt" redis:"dbUpdatedAt"`
		DBCheckedAt int64  `json:"dbCheckedAt" redis:"dbCheckedAt"`
		Versions    int    `json:"versions" redis:"versions"`
	}

	ScanFinding struct {
		ID             string `json:"id"`
		Package        string `json:"package"`
		Version        string `json:"version"`
		FixedVersion   string `json:"fixedVersion,omitempty"`
		Severity       string `json:"severity"`
		SeveritySource string `json:"severitySource,omitempty"`
		// The CVSS base score, 0 to 10; absent when no source scored it.
		Score       float64 `json:"score,omitempty"`
		Status      string  `json:"status,omitempty"`
		Title       string  `json:"title,omitempty"`
		URL         string  `json:"url,omitempty"`
		Type        string  `json:"type,omitempty"`
		Target      string  `json:"target,omitempty"`
		FirstSeenAt int64   `json:"firstSeenAt"`
	}

	// An empty Severity asks for every one.
	ScanFindingsQuery struct {
		Offset   int
		Limit    int
		Severity string
	}

	// One repository's versions by scan state; Worst is the scanned version with the most severe findings, and nil says
	// none was scanned, never that there are no findings.
	ScanRollup struct {
		Scanned     int         `json:"scanned"`
		Pending     int         `json:"pending"`
		Failed      int         `json:"failed"`
		Unsupported int         `json:"unsupported"`
		Skipped     int         `json:"skipped"`
		Worst       *ScanTotals `json:"worst,omitempty"`
	}

	ScanFindingsPage struct {
		Digest  string        `json:"digest"`
		Summary ScanSummary   `json:"summary"`
		Total   int           `json:"total"`
		Offset  int           `json:"offset"`
		Items   []ScanFinding `json:"items"`
	}

	// Items holds at most MaxScanDiffItems, the most severe first; Total and the counts cover them all.
	ScanDiffGroup struct {
		Total   int           `json:"total"`
		Counts  ScanCounts    `json:"counts"`
		Fixable ScanCounts    `json:"fixable"`
		Items   []ScanFinding `json:"items"`
	}

	ScanDiff struct {
		A          string        `json:"a"`
		B          string        `json:"b"`
		Introduced ScanDiffGroup `json:"introduced"`
		Resolved   ScanDiffGroup `json:"resolved"`
		Unchanged  ScanDiffGroup `json:"unchanged"`
	}

	// The repositories the scanner waits for a pull token of, and the registry reader's answer for one (no token: none to give).
	ScanPulls struct {
		Repositories []string `json:"repositories"`
	}

	ScanPullToken struct {
		Repository string `json:"repository"`
		Token      string `json:"token"`
	}

	// What the scanner keeps of one version on its volume.
	ScanReport struct {
		Digest   string        `json:"digest"`
		Summary  ScanSummary   `json:"summary"`
		Findings []ScanFinding `json:"findings"`
	}
)
