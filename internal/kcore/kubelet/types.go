package kubelet

import (
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/telark/telark/internal/kcore/constants"
	"k8s.io/client-go/kubernetes"
)

type (
	Client struct {
		http *http.Client
		port int
	}

	Tokens struct {
		kube      kubernetes.Interface
		namespace string
		account   string
		mu        sync.Mutex
		held      string
		renewAt   time.Time
	}

	bearer struct {
		base   http.RoundTripper
		tokens *Tokens
	}

	PodRef struct {
		Namespace string
		Name      string
	}

	// Storage holds, per pod, the bytes its containers write to the node (root filesystem and logs) and the bytes
	// used on its persistent volume claims.
	Storage map[PodRef]PodStorage

	PodStorage struct {
		Containers map[string]uint64
		Volumes    uint64
	}

	// Counters are cumulative since each container started; Network is the pod's, shared by its containers, and
	// nil when the runtime reports none. IO is the pod's own row, over all its containers, nil without one.
	Counters map[PodRef]*PodCounters

	PodCounters struct {
		Containers map[string]*ContainerCounters
		Network    *NetworkCounters
		IO         *ContainerCounters
		interfaces map[string]*netSeries
	}

	netSeries [constants.KubeletNetSeries]float64

	// CFS, IO and Cache say whether the runtime reported the series at all: a container without a CPU limit has
	// no CFS periods, and some runtimes report no IO operations.
	ContainerCounters struct {
		CFSPeriods   float64
		CFSThrottled float64
		CFS          bool
		Reads        float64
		Writes       float64
		IO           bool
		PageCache    float64
		Cache        bool
	}

	ContainerRates struct {
		Reads     float64
		Writes    float64
		IO        bool
		Throttled float64
		Periods   float64
	}

	NetworkCounters struct {
		RxBytes   float64
		TxBytes   float64
		RxPackets float64
		TxPackets float64
		Errors    float64
		Drops     float64
	}

	// Counts the bytes read, so a body past its cap is refused instead of parsed short.
	countingReader struct {
		r    io.Reader
		read int64
	}

	sample struct {
		name   string
		labels map[string]string
		value  float64
	}

	summaryDoc struct {
		Pods []podDoc `json:"pods"`
	}

	podDoc struct {
		PodRef     refDoc         `json:"podRef"`
		Containers []containerDoc `json:"containers"`
		Volumes    []volumeDoc    `json:"volume"`
	}

	refDoc struct {
		Name      string `json:"name"`
		Namespace string `json:"namespace"`
	}

	containerDoc struct {
		Name   string `json:"name"`
		Rootfs *fsDoc `json:"rootfs"`
		Logs   *fsDoc `json:"logs"`
	}

	fsDoc struct {
		UsedBytes *uint64 `json:"usedBytes"`
	}

	volumeDoc struct {
		UsedBytes *uint64 `json:"usedBytes"`
		PVCRef    *refDoc `json:"pvcRef"`
	}
)
