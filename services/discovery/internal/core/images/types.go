package images

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/api/images"
	appresource "github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/internal/api/resources/telarkconfig"
	kimages "github.com/telark/telark/internal/kcore/images"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"
)

type (
	Logger interface {
		Info(msg string)
		Warn(msg string)
	}

	Scanner interface {
		Findings(ctx context.Context, digest string, query imagedata.ScanFindingsQuery) (*imagedata.ScanFindingsPage, error)
		Diff(ctx context.Context, a, b string) (*imagedata.ScanDiff, error)
		Scan(ctx context.Context, image imagedata.RegistryImage) error
	}

	Settings struct {
		Kube      kubernetes.Interface
		Redis     *goredis.Client
		Excluded  func(context.Context) ([]string, error)
		Logger    Logger
		Interval  time.Duration
		Retention time.Duration
		// The registry reader's side: the Secret reference, the reader's ServiceAccount (empty when it is off) and its namespace.
		RegistrySecret func(context.Context) (*telarkconfig.SecretRef, error)
		ReaderAccount  string
		Namespace      string
		Applications   func() ([]*appresource.Application, error)
		Application    func(name string) (*appresource.Application, error)
		// nil without metrics-server: the versions then carry no live usage.
		Metrics metricsclient.Interface
		// nil without the scanner: no version is queued for a scan.
		Scanning func(context.Context) (*telarkconfig.ScanningConfig, error)
		// Set with Scanning.
		Scanner Scanner
	}

	// Collector is a leadergate.Runnable: one pass when it takes leadership, then one per interval.
	Collector struct {
		settings Settings
	}

	workloadKey struct {
		namespace string
		kind      string
		name      string
	}

	specDigest struct {
		spec   string
		digest string
	}

	// What one pass folds pages into; a page is dropped once folded.
	aggregate struct {
		excluded   map[string]bool
		pods       int
		containers int
		unresolved int
		repos      map[string]*repoAgg
		workloads  map[workloadKey]map[string]*containerAgg
		tagged     map[string]map[string]map[workloadKey]bool
		pulls      map[workloadKey]map[string]int
		parsed     map[string]parsedRef // pods of one workload share their images: each is parsed once per pass
		// What metrics-server reported for each pod's containers; nil when it was not read.
		readings map[types.NamespacedName]map[string]imagedata.Resources
	}

	repoAgg struct {
		versions   map[string]*versionAgg
		namespaces map[string]int
		tags       map[string]int
		workloads  map[workloadKey]bool
		pulls      map[string]int
		pods       int
		restarts   int
		oomKills   int
		lastPod    types.UID
		usage      usageAgg
	}

	versionAgg struct {
		local    bool
		tags     map[string]int
		refs     map[imagedata.WorkloadRef]int
		pods     int
		restarts int
		oomKills int
		lastPod  types.UID
		usage    usageAgg
	}

	usageAgg struct {
		containers int
		used       imagedata.Resources
		requests   resourceAgg
		limits     resourceAgg
	}

	// Sums over the containers that set the value, so one without a request doesn't pull the average down.
	resourceAgg struct {
		sum       imagedata.Resources
		cpuSet    int
		memorySet int
	}

	containerAgg struct {
		container string
		init      bool
		digests   map[specDigest]int
		local     map[string]bool
		restarts  int
		oomKills  int
	}

	repoDigest struct {
		repository string
		digest     string
	}

	// The merged state one pass writes; built from the aggregate and the stored records.
	passState struct {
		now        int64
		hour       int64
		cutoff     int64
		truncated  bool
		rebuild    bool
		retention  time.Duration
		events     map[string][]imagedata.DigestEvent
		moved      map[string]bool
		movedTo    map[repoDigest]bool
		lastChange map[string]int64
		owners     map[workloadKey]imagedata.AppRef
		running    []imagedata.RegistryImage
	}

	containerEntry struct {
		workload workloadKey
		member   string
		field    string
		pods     int
	}

	parsedRef struct {
		ref kimages.Reference
		ok  bool
	}

	rankedKey[K comparable] struct {
		key  K
		name string
		pods int
	}

	// What one hash needs: the changed fields, the fields to drop, and the bytes of every field it keeps.
	hashSync struct {
		key  string
		set  map[string]string
		del  []string
		size int
	}

	// Queues writes in pipelines of ImagesReadBatch commands under the pass's byte budget.
	writer struct {
		pipe      goredis.Pipeliner
		err       error
		queued    int
		bytes     int
		truncated bool
	}

	// Available says the scanner is deployed, Enabled that the settings let it scan. Database is absent until it reported one.
	ScanningData struct {
		Available bool                `json:"available"`
		Enabled   bool                `json:"enabled"`
		Database  *imagedata.ScanMeta `json:"database,omitempty"`
	}

	// A side without a scan is pending.
	ScanSides struct {
		A *imagedata.ScanSummary `json:"a,omitempty"`
		B *imagedata.ScanSummary `json:"b,omitempty"`
	}

	CompareScans struct {
		Scanning ScanningData `json:"scanning"`
		Scans    ScanSides    `json:"scans"`
	}

	ListData struct {
		Enabled      bool                          `json:"enabled"`
		CollectedAt  int64                         `json:"collectedAt"`
		Complete     bool                          `json:"complete"`
		Truncated    bool                          `json:"truncated"`
		Unresolved   int                           `json:"unresolved"`
		Repositories []imagedata.RepositorySummary `json:"repositories"`
		Scanning     ScanningData                  `json:"scanning"`
	}

	RepositoryVersion struct {
		imagedata.Version
		Running  bool                    `json:"running"`
		Registry *imagedata.RegistryMeta `json:"registry,omitempty"`
		// Absent while the version is pending, or without the scanner.
		Scan *imagedata.ScanSummary `json:"scan,omitempty"`
		// Only when the order is known: how many newer versions it trails, from the newest one running.
		Behind *int `json:"behind,omitempty"`
		// The usage sampler's score over the version's last day; absent until it has enough samples.
		Health *imagedata.Health `json:"health,omitempty"`
	}

	WorkloadPull struct {
		Namespace string `json:"namespace"`
		Kind      string `json:"kind"`
		Name      string `json:"name"`
	}

	WorkloadPullSecrets struct {
		WorkloadPull
		Secrets []string `json:"secrets"`
	}

	WorkloadContainer struct {
		Namespace string `json:"namespace"`
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		imagedata.ContainerImage
		Scan *imagedata.ScanSummary `json:"scan,omitempty"`
	}

	ApplicationData struct {
		Application string              `json:"application"`
		CollectedAt int64               `json:"collectedAt"`
		Containers  []WorkloadContainer `json:"containers"`
		Scanning    ScanningData        `json:"scanning"`
	}

	RegistryAccessData struct {
		State          string                  `json:"state"`
		Secret         *telarkconfig.SecretRef `json:"secret,omitempty"`
		CheckedAt      int64                   `json:"checkedAt,omitempty"`
		Namespace      string                  `json:"namespace"`
		ServiceAccount string                  `json:"serviceAccount"`
	}

	RepositoryData struct {
		Repository  string                  `json:"repository"`
		RegistryURL string                  `json:"registryUrl"`
		OrderKnown  bool                    `json:"orderKnown"`
		CollectedAt int64                   `json:"collectedAt"`
		Versions    []RepositoryVersion     `json:"versions"`
		History     []imagedata.DigestEvent `json:"history"`
		Pulls       []WorkloadPullSecrets   `json:"pulls"`
		// The lowest score of its versions, as on the list.
		Health *imagedata.Health `json:"health,omitempty"`
		// As on the list row: its applications, and the oldest running version's age and lineup.
		Applications      []imagedata.AppRef `json:"applications,omitempty"`
		ApplicationsTotal int                `json:"applicationsTotal,omitempty"`
		OldestSince       int64              `json:"oldestSince,omitempty"`
		Lineup            []bool             `json:"lineup,omitempty"`
		Scanning          ScanningData       `json:"scanning"`
	}
)
