package images

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
)

type (
	Logger interface {
		Info(msg string)
		Warn(msg string)
	}

	Settings struct {
		Kube      kubernetes.Interface
		Redis     *goredis.Client
		Excluded  func(context.Context) ([]string, error)
		Logger    Logger
		Interval  time.Duration
		Retention time.Duration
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
	}

	repoAgg struct {
		versions   map[string]*versionAgg
		namespaces map[string]int
		tags       map[string]int
		workloads  map[workloadKey]bool
		pods       int
		restarts   int
		oomKills   int
		lastPod    types.UID
	}

	versionAgg struct {
		local    bool
		tags     map[string]int
		refs     map[imagedata.WorkloadRef]int
		pods     int
		restarts int
		oomKills int
		lastPod  types.UID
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
	}

	containerEntry struct {
		workload workloadKey
		field    string
		pods     int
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

	ListData struct {
		Enabled      bool                          `json:"enabled"`
		CollectedAt  int64                         `json:"collectedAt"`
		Complete     bool                          `json:"complete"`
		Truncated    bool                          `json:"truncated"`
		Unresolved   int                           `json:"unresolved"`
		Repositories []imagedata.RepositorySummary `json:"repositories"`
	}

	RepositoryVersion struct {
		imagedata.Version
		Running bool `json:"running"`
	}

	RepositoryData struct {
		Repository  string                  `json:"repository"`
		OrderKnown  bool                    `json:"orderKnown"`
		CollectedAt int64                   `json:"collectedAt"`
		Versions    []RepositoryVersion     `json:"versions"`
		History     []imagedata.DigestEvent `json:"history"`
	}
)
