package runner

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/services/exporter/internal/releases/audit"
	"github.com/telark/telark/services/exporter/internal/releases/consumer"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/values"
)

type Config struct {
	Dir       string
	Retention time.Duration
	MaxBytes  int64
	Valkey    *redis.Client
	// Keys needs no Dir: it is below the one here.
	Keys keys.Config
	// Audit is nil without audit ingest.
	Audit *audit.Config
}

type Runner struct {
	cfg    Config
	cancel context.CancelFunc
	done   chan struct{}

	mu       sync.Mutex
	keeper   *keys.Keeper
	recorder phase
	listener phase
	// parts and server stay after they ended, for what they counted, until the next ones take over.
	parts  parts
	server *audit.Server
	past   Counters
}

type parts struct {
	values   *values.Store
	ledger   *ledger.Ledger
	consumer *consumer.Consumer
}

type phase struct {
	name     string
	state    string
	since    time.Time
	failure  string
	failedAt time.Time
}

type Status struct {
	Recorder Phase `json:"recorder"`
	// Listener is absent without audit ingest.
	Listener  *Phase       `json:"listener,omitempty"`
	Counters  Counters     `json:"counters"`
	Keys      []KeyProblem `json:"keys"`
	DiskBytes int64        `json:"diskBytes"`
	DiskLimit int64        `json:"diskLimit"`
}

// Phase keeps the last error after it is over.
type Phase struct {
	State       string    `json:"state"`
	Since       time.Time `json:"since"`
	LastError   string    `json:"lastError,omitempty"`
	LastErrorAt time.Time `json:"lastErrorAt,omitzero"`
}

// Counters start at zero with the process.
type Counters struct {
	Writes    uint64 `json:"writes"`
	Gaps      uint64 `json:"gaps"`
	Foreign   uint64 `json:"foreign"`
	Refused   uint64 `json:"refused"`
	Truncated uint64 `json:"truncated"`
	Skipped   uint64 `json:"skipped"`
}

type KeyProblem struct {
	Key     string    `json:"key,omitempty"`
	State   string    `json:"state"`
	Secret  string    `json:"secret,omitempty"`
	KnownID string    `json:"knownId,omitempty"`
	FoundID string    `json:"foundId,omitempty"`
	Since   time.Time `json:"since,omitzero"`
	Exact   bool      `json:"exact"`
}
