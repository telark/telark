package shared

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/telark/telark/internal/api/base"
	"github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/logger"
)

type debounceEntry struct {
	lastEmit   time.Time
	suppressed int64
}

var (
	durationLogMu     sync.Mutex
	durationLogTable  = map[string]*debounceEntry{}
	durationLogDedup  atomic.Int64
	durationLogConfig sync.Once
)

func loadDurationLogConfig() {
	dedup := int64(constants.DefaultExporterDurationLogDedupSec)
	if raw := strings.TrimSpace(os.Getenv(constants.EnvExporterDurationLogDedupSec)); raw != constants.EmptyString {
		if v, err := strconv.Atoi(raw); err == nil && v >= constants.DefaultInitValue {
			dedup = int64(v)
		}
	}
	durationLogDedup.Store(dedup)
}

func isExporterDurationLogActive(service base.Service) bool {
	durationLogConfig.Do(loadDurationLogConfig)
	return service == base.Exporter
}

func observeExporterCall(
	service base.Service,
	method base.Method,
	endpoint base.Endpoint,
	resp *http.Response,
	err error,
	elapsed time.Duration,
) {
	if !isExporterDurationLogActive(service) {
		return
	}
	statusCode := constants.NoStatusCode
	if resp != nil {
		statusCode = resp.StatusCode
	}
	elapsedMs := elapsed.Milliseconds()
	if err == nil && statusCode > constants.DefaultInitValue && statusCode < http.StatusBadRequest {
		return
	}
	safeEndpoint := string(sanitizeEndpoint(endpoint))
	emit, suppressed := shouldEmitError(string(service), string(method), safeEndpoint, statusCode)
	if !emit {
		return
	}
	line := fmt.Sprintf(
		string(constants.LogExporterCallError),
		string(service), string(method), safeEndpoint, statusCode, elapsedMs, suppressed,
		redactEndpointError(err, endpoint),
	)
	// A 4xx is the peer answering, not a fault: the caller already gets the
	// status back and decides whether it is an error.
	if err == nil && statusCode < http.StatusInternalServerError {
		logger.NewCustomLogger(constants.LoggerPrefixRest).Debug(line)
		return
	}
	logger.NewCustomLogger(constants.LoggerPrefixRest).Warn(line)
}

func shouldEmitError(service, method, endpoint string, statusCode int) (bool, int64) {
	key := fmt.Sprintf("%s|%s|%s|%d", service, method, endpoint, statusCode)
	window := time.Duration(durationLogDedup.Load()) * time.Second
	now := time.Now()
	durationLogMu.Lock()
	defer durationLogMu.Unlock()
	entry, ok := durationLogTable[key]
	if !ok {
		durationLogTable[key] = &debounceEntry{lastEmit: now}
		return true, constants.DefaultInitValue
	}
	if window == constants.DefaultInitValue || now.Sub(entry.lastEmit) >= window {
		suppressed := entry.suppressed
		entry.lastEmit = now
		entry.suppressed = constants.DefaultInitValue
		return true, suppressed
	}
	entry.suppressed++
	return false, entry.suppressed
}
