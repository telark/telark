package constants

import (
	"time"

	"github.com/telark/telark/internal/data/errors"
)

// Kubelet reads: what each node's kubelet reports on its own port, through the nodes/stats and nodes/metrics
// subresources it authorizes, never the API server's node proxy.
const (
	KubeletTimeout      = 10 * time.Second
	KubeletScheme       = "https"
	KubeletSummaryPath  = "/stats/summary"
	KubeletCadvisorPath = "/metrics/cadvisor"
	KubeletAccept       = "Accept"
	KubeletAcceptText   = "text/plain;version=0.0.4"
	KubeletAcceptJSON   = "application/json" // the summary answers 406 to the text type
	// A node with 110 pods answers about 1 MiB of summary and a few MiB of cAdvisor text.
	KubeletMaxSummaryBytes = 16 << 20
	KubeletMaxMetricsBytes = 32 << 20
	KubeletMaxLineBytes    = 64 << 10
	KubeletLineBuffer      = 4 << 10
	KubeletPauseContainer  = "POD"
	KubeletLabelNamespace  = "namespace"
	KubeletLabelPod        = "pod"
	KubeletLabelContainer  = "container"
	KubeletLabelInterface  = "interface"
	KubeletComment         = '#'
	KubeletLabelsOpen      = '{'
	KubeletLabelsClose     = '}'
	KubeletLabelAssign     = '='
	KubeletLabelQuote      = '"'
	KubeletLabelEscape     = '\\'
	KubeletLabelSeparator  = ','
	KubeletEscapedNewline  = 'n'
	KubeletNewline         = '\n'
	KubeletFloatBits       = 64
	KubeletNameEnd         = "{ "
	KubeletSpace           = " "
)

// The network series kept per pod and interface, in their order.
const (
	KubeletNetRxBytes = iota
	KubeletNetTxBytes
	KubeletNetRxPackets
	KubeletNetTxPackets
	KubeletNetRxErrors
	KubeletNetTxErrors
	KubeletNetRxDropped
	KubeletNetTxDropped
	KubeletNetSeries
)

// The cAdvisor series the reader keeps; every other line is skipped unparsed.
const (
	MetricCFSPeriods   = "container_cpu_cfs_periods_total"
	MetricCFSThrottled = "container_cpu_cfs_throttled_periods_total"
	MetricFSReads      = "container_fs_reads_total"
	MetricFSWrites     = "container_fs_writes_total"
	MetricMemoryCache  = "container_memory_cache"
	MetricNetRxBytes   = "container_network_receive_bytes_total"
	MetricNetTxBytes   = "container_network_transmit_bytes_total"
	MetricNetRxPackets = "container_network_receive_packets_total"
	MetricNetTxPackets = "container_network_transmit_packets_total"
	MetricNetRxErrors  = "container_network_receive_errors_total"
	MetricNetTxErrors  = "container_network_transmit_errors_total"
	MetricNetRxDropped = "container_network_receive_packets_dropped_total"
	MetricNetTxDropped = "container_network_transmit_packets_dropped_total"
)

const (
	ErrKubeletTransport errors.Error = "kubelet transport: %w"
	ErrKubeletHost      errors.Error = "kubelet host %q is not an IP address"
	ErrKubeletRequest   errors.Error = "kubelet %s %s: %w"
	ErrKubeletStatus    errors.Error = "kubelet %s %s answered HTTP %d"
	ErrKubeletTooLarge  errors.Error = "kubelet %s %s answered more than %d bytes"
	ErrKubeletDecode    errors.Error = "kubelet %s %s: decode: %w"
	ErrKubeletRedirect  errors.Error = "kubelet redirects are not followed"
	ErrKubeletToken     errors.Error = "kubelet token of %s/%s: %w"
)

// The reads send a token of a ServiceAccount that may only get nodes/stats and nodes/metrics, minted at the API
// server's floor (10 minutes) and renewed with a fifth of its life left.
const (
	KubeletAuthorization   = "Authorization"
	KubeletBearer          = "Bearer "
	KubeletTokenSeconds    = 600
	KubeletTokenRenewShare = 5
)
