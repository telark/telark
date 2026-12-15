package imageusage

import (
	"context"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/kcore/kubelet"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes"
	metricsclient "k8s.io/metrics/pkg/client/clientset/versioned"
)

type (
	Logger interface {
		Info(msg string)
		Warn(msg string)
	}

	Settings struct {
		Kube      kubernetes.Interface
		Metrics   metricsclient.Interface
		Redis     *goredis.Client
		Excluded  func(context.Context) ([]string, error)
		Logger    Logger
		Interval  time.Duration
		Hourly    time.Duration
		Daily     time.Duration
		MaxSeries int
		// Nil when no kubelet client could be built: network, storage and throttling are then left out.
		Kubelet Kubelet
	}

	Kubelet interface {
		Storage(ctx context.Context, host string) (kubelet.Storage, error)
		Counters(ctx context.Context, host string, keep func(kubelet.PodRef) bool) (kubelet.Counters, error)
	}

	// Sampler is a leadergate.Runnable. Its sampling state belongs to the one goroutine that runs it; Compare
	// reads only Valkey.
	Sampler struct {
		settings Settings
		pods     map[types.NamespacedName]*podInfo
		indexed  time.Time
		series   map[string]*accumulator
		// Every stored series and its last write, so the cap needs no read per sample.
		known  map[string]int64
		hour   int64
		carry  bool
		capped bool
		// True while metrics-server answers nothing, so its outage is logged once.
		blind bool
		// The same for the kubelets: true while some node answers nothing.
		deaf bool
		// Each pod's last counters, to turn the next ones into rates.
		previous map[types.NamespacedName]*counted
		// The occurrences of each event already added, and the pods whose start is already timed.
		events map[types.UID]int32
		timed  map[types.UID]bool
	}

	counted struct {
		uid      types.UID
		at       time.Time
		counters *kubelet.PodCounters
	}

	// One pod's reading of a tick: what it stores now, and its counters as rates per second since the last tick.
	nodeReading struct {
		storage    *kubelet.PodStorage
		counters   *kubelet.PodCounters
		containers map[string]kubelet.ContainerRates
		network    *kubelet.NetworkCounters
	}

	nodeResult struct {
		storage  kubelet.Storage
		counters kubelet.Counters
		err      error
	}

	workloadKey struct {
		namespace string
		kind      string
		name      string
	}

	series struct {
		repository string
		digest     string
		workload   workloadKey
		container  string
	}

	// One container of one workload on one repository, whatever the digest.
	slot struct {
		repository string
		workload   workloadKey
		container  string
	}

	change struct {
		slot     slot
		current  string
		previous string
	}

	podInfo struct {
		uid         types.UID
		host        string
		hostNetwork bool
		created     time.Time
		ready       time.Time
		started     int64
		only        string
		containers  map[string]*containerInfo
	}

	containerInfo struct {
		id         string
		repository string
		restarts   int
		oom        bool
		running    time.Time
		baseline   Bucket
	}

	usage struct {
		cpu uint32
		mem uint32
	}

	// One series' current hour: every usage sample of every replica, and what the pods' statuses add.
	accumulator struct {
		info       *containerInfo
		cpu        []uint32
		mem        []uint32
		podSeconds uint64
		current    uint64
		pods       uint64
		restarts   uint64
		oomKills   uint64
		carried    *Bucket
		loaded     bool
		extra      extraAccumulator
		carriedX   *Extra
	}

	// What the kubelet readings and the pods' events add to a series' current hour: sums of KiB and of rates per
	// second, with the number of readings of each kind, and timings in milliseconds.
	extraAccumulator struct {
		storage   uint64
		cache     uint64
		net       uint64
		io        uint64
		ephemeral float64
		volumes   float64
		pageCache float64
		network   kubelet.NetworkCounters
		reads     float64
		writes    float64
		throttled float64
		periods   float64
		starts    []uint32
		ready     []uint32
		pulls     []uint32
		image     uint64
		probes    uint64
	}

	// Bucket is one hour or one day of one series, per replica: CPU in millicores, memory in KiB. Samples counts
	// the usage readings, PodSeconds the time its pods ran, with or without readings.
	Bucket struct {
		PodSeconds uint64
		Samples    uint64
		Pods       uint64
		CPUAvg     uint64
		CPUP95     uint64
		CPUMax     uint64
		MemAvg     uint64
		MemP95     uint64
		MemMax     uint64
		Restarts   uint64
		OOMKills   uint64
		CPURequest uint64
		CPULimit   uint64
		MemRequest uint64
		MemLimit   uint64
		Config     uint64
		Flags      uint64
	}

	// Extra sits beside a Bucket in its own hash, so a bucket stays short. Network and IO are per replica and hour;
	// Present says which of them, and CFS throttling (basis points of periods), the runtime reported.
	Extra struct {
		Samples       uint64
		Present       uint64
		PageCache     uint64
		Ephemeral     uint64
		Volumes       uint64
		RxBytes       uint64
		TxBytes       uint64
		RxPackets     uint64
		TxPackets     uint64
		NetErrors     uint64
		NetDrops      uint64
		ReadOps       uint64
		WriteOps      uint64
		Throttle      uint64
		Starts        uint64
		StartP50      uint64
		StartP95      uint64
		ReadyP50      uint64
		ReadyP95      uint64
		Pulls         uint64
		PullP50       uint64
		ImageBytes    uint64
		ProbeFailures uint64
	}

	stats struct {
		avg  uint64
		p95  uint64
		peak uint64
	}

	point struct {
		at     int64
		bucket Bucket
		extra  Extra
	}

	usageMeta struct {
		LastSampleAt int64 `redis:"lastSampleAt"`
		Metrics      bool  `redis:"metrics"`
		Kubelet      bool  `redis:"kubelet"`
		Capped       bool  `redis:"capped"`
	}

	Query struct {
		Repository string
		A          string
		B          string
		Workload   string
	}

	Candidate struct {
		Namespace string `json:"namespace"`
		Kind      string `json:"kind"`
		Name      string `json:"name"`
		Container string `json:"container"`
	}

	// A and B are the two medians (rates per pod-day for restarts); a verdict says "observed with", never "caused by".
	Verdict struct {
		Metric        string   `json:"metric"`
		Outcome       string   `json:"outcome"`
		Confidence    string   `json:"confidence"`
		ChangePercent float64  `json:"changePercent"`
		A             float64  `json:"a"`
		B             float64  `json:"b"`
		Reasons       []string `json:"reasons"`
	}

	// CPU in millicores, memory in bytes.
	Metric struct {
		Median  float64 `json:"median"`
		P95     float64 `json:"p95"`
		Max     uint64  `json:"max"`
		Request uint64  `json:"request"`
		Limit   uint64  `json:"limit"`
	}

	Point struct {
		At        int64  `json:"t"`
		CPU       uint64 `json:"cpu"`
		CPUP95    uint64 `json:"cpuP95"`
		Memory    uint64 `json:"memory"`
		MemoryP95 uint64 `json:"memoryP95"`
		Pods      uint64 `json:"pods"`
	}

	Side struct {
		Workloads         int               `json:"workloads"`
		Hours             int               `json:"hours"`
		PodDays           float64           `json:"podDays"`
		Pods              float64           `json:"pods"`
		CPU               Metric            `json:"cpu"`
		Memory            Metric            `json:"memory"`
		Restarts          uint64            `json:"restarts"`
		OOMKills          uint64            `json:"oomKills"`
		RestartsPerPodDay float64           `json:"restartsPerPodDay"`
		OOMKillsPerPodDay float64           `json:"oomKillsPerPodDay"`
		From              int64             `json:"from"`
		To                int64             `json:"to"`
		Hourly            []Point           `json:"hourly"`
		Daily             []Point           `json:"daily"`
		Network           Network           `json:"network"`
		Storage           Storage           `json:"storage"`
		Throttling        Throttling        `json:"throttling"`
		MemoryTrend       MemoryTrend       `json:"memoryTrend"`
		Startup           Startup           `json:"startup"`
		Pulls             Pulls             `json:"pulls"`
		Probes            Probes            `json:"probes"`
		Stalled           bool              `json:"stalled"`
		RightSizing       *RightSizing      `json:"rightSizing,omitempty"`
		Health            *imagedata.Health `json:"health,omitempty"`
	}

	// Per replica and second, medians of the hours; Ratio is received over sent bytes. A hostNetwork pod would
	// show its node's traffic, so it is left out.
	Network struct {
		Reported    bool    `json:"reported"`
		HostNetwork bool    `json:"hostNetwork"`
		RxBytes     float64 `json:"rxBytes"`
		TxBytes     float64 `json:"txBytes"`
		RxPackets   float64 `json:"rxPackets"`
		TxPackets   float64 `json:"txPackets"`
		Errors      float64 `json:"errors"`
		Drops       float64 `json:"drops"`
		Ratio       float64 `json:"ratio"`
	}

	// Bytes per replica; growth in MiB per hour; IOPS only where the runtime reports IO operations.
	Storage struct {
		Reported        bool    `json:"reported"`
		Ephemeral       uint64  `json:"ephemeral"`
		Volumes         uint64  `json:"volumes"`
		EphemeralGrowth float64 `json:"ephemeralGrowth"`
		IOReported      bool    `json:"ioReported"`
		ReadIOPS        float64 `json:"readIops"`
		WriteIOPS       float64 `json:"writeIops"`
	}

	// The share of CFS periods throttled; reported only for containers with a CPU limit.
	Throttling struct {
		Reported bool    `json:"reported"`
		Ratio    float64 `json:"ratio"`
	}

	// Slope of the hourly working set in MiB per hour; a likely leak is a steady rise.
	MemoryTrend struct {
		Slope      float64 `json:"slope"`
		LikelyLeak bool    `json:"likelyLeak"`
		PageCache  uint64  `json:"pageCache"`
	}

	// Seconds from the pod's creation to its containers' start and to Ready.
	Startup struct {
		Count      uint64  `json:"count"`
		StartedP50 float64 `json:"startedP50"`
		StartedP95 float64 `json:"startedP95"`
		ReadyP50   float64 `json:"readyP50"`
		ReadyP95   float64 `json:"readyP95"`
	}

	Pulls struct {
		Count      uint64  `json:"count"`
		P50        float64 `json:"p50"`
		ImageBytes uint64  `json:"imageBytes"`
	}

	Probes struct {
		Failures   uint64  `json:"failures"`
		PerPodHour float64 `json:"perPodHour"`
	}

	// From p95 plus headroom; Idle is what all replicas would free at the current requests.
	RightSizing struct {
		CPURequest    uint64  `json:"cpuRequest"`
		CPULimit      uint64  `json:"cpuLimit"`
		MemoryRequest uint64  `json:"memoryRequest"`
		MemoryLimit   uint64  `json:"memoryLimit"`
		IdleCores     float64 `json:"idleCores"`
		IdleGiB       float64 `json:"idleGiB"`
	}

	// Hours both versions ran in, whether the rollout stalled, and how often the workload went back to A.
	Rollout struct {
		Hours     int  `json:"hours"`
		Stalled   bool `json:"stalled"`
		Rollbacks int  `json:"rollbacks"`
	}

	Sides struct {
		A Side `json:"a"`
		B Side `json:"b"`
	}

	CompareData struct {
		Repository       string      `json:"repository"`
		A                string      `json:"a"`
		B                string      `json:"b"`
		Enabled          bool        `json:"enabled"`
		SampledAt        int64       `json:"sampledAt"`
		MetricsAvailable bool        `json:"metricsAvailable"`
		KubeletAvailable bool        `json:"kubeletAvailable"`
		Capped           bool        `json:"capped"`
		Tier             int         `json:"tier"`
		Aligned          string      `json:"aligned"`
		Workload         *Candidate  `json:"workload"`
		Rollout          *Rollout    `json:"rollout"`
		Candidates       []Candidate `json:"candidates"`
		Sides            Sides       `json:"sides"`
		Verdicts         []Verdict   `json:"verdicts"`
	}

	// What the analyzer's image rules read for one container whose version changed: a before-and-after verdict.
	Comparison struct {
		Container  string  `json:"container"`
		Repository string  `json:"repository"`
		From       string  `json:"from"`
		To         string  `json:"to"`
		At         int64   `json:"at"`
		Memory     Verdict `json:"memory"`
		Restarts   Verdict `json:"restarts"`
	}
)
