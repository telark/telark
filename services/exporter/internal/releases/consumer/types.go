package consumer

import (
	"os"
	"sync/atomic"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/keys"
	"github.com/telark/telark/services/exporter/internal/releases/ledger"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"github.com/telark/telark/services/exporter/internal/releases/pairing"
	"github.com/telark/telark/services/exporter/internal/releases/values"
)

type Config struct {
	// Dir holds the journal and the pairing index.
	Dir        string
	Ledger     *ledger.Ledger
	Values     *values.Store
	Keys       *keys.Keeper
	Valkey     *redis.Client
	SigningKey string
	Pairing    pairing.Options
	// JournalBytes limits what the journal keeps; its file can grow to twice that.
	JournalBytes int64
}

// Consumer is the only one to use its engine: everything but Take, Erase and the counters belongs to one goroutine.
type Consumer struct {
	cfg     Config
	engine  *pairing.Engine
	journal *journal
	takes   chan *take
	erases  chan *erasure
	stopped chan struct{}
	refused atomic.Uint64
	foreign atomic.Uint64
	writes  atomic.Uint64
	gaps    atomic.Uint64

	// waiting are the takes the next batch starts with, and work is a batch not stored yet.
	waiting []*take
	work    *batch
	// markers are all of the ledger, and epoch is the highest one known: of the ledger, of Valkey and of any record.
	markers   ledger.Markers
	epoch     uint64
	published time.Time
	// unwiped says that the ledger holds a marker the value store may not follow yet.
	unwiped bool
	// missed are the gaps the next append tells. One without an end is still going on.
	missed []*model.Gap
	// notes are entries the next append takes along.
	notes []model.Entry
	// periods are those without values the ledger holds. It is nil until the first one is offered.
	periods map[periodKey]struct{}
	// gone are the stream entries to delete, all of them stored.
	gone    []string
	more    bool
	retryAt time.Time
	delay   time.Duration
	indexed time.Time
	amended time.Time
}

type take struct {
	events []model.Event
	done   chan struct{}
}

type erasure struct {
	order model.Erase
	done  chan erased
}

type erased struct {
	count int
	err   error
}

// batch goes through the steps of a cycle once: when the disk is full, the same step is tried again.
type batch struct {
	now    time.Time
	step   int
	ids    []string
	takes  []*take
	inputs []input
	values []releases.Sealed
	// gaps stand for the records of another contract version.
	gaps     []model.Entry
	sessions []model.Entry
	// periods are what the keeper offered, to be let go of once the batch is stored.
	periods []keys.Period
	out     []model.Entry
	journal pairing.Journal
	late    []*model.Event
	amended bool
	// newest, told and heard find what comes twice within the batch, which the engine does not know yet.
	newest map[string]uint64
	told   map[writeKey]pairing.Telling
	heard  map[string]struct{}
}

// input is a record or an event for the engine. entry is its ledger entry, if it gets one.
type input struct {
	record *releases.Record
	event  *model.Event
	entry  *model.Entry
}

type writeKey struct {
	group, resource, namespace, name, uid, version, previous string
}

// periodKey tells the entry of a period's start from the one of its end.
type periodKey struct {
	id    string
	ended bool
}

// journal is a file of frames, each written once the ledger holds what it is about.
type journal struct {
	path  string
	limit int64
	file  *os.File
	size  int64
	// base is the size after the last rewrite.
	base int64
	// held is every frame so far in one.
	held frame
	// cut counts what a crash left of the last frame, and lost is the time of any other frame that cannot be read.
	cut  int64
	lost *model.Damage
}

type frame struct {
	At time.Time `json:"at"`
	// Since is the time before which the journal is no longer needed.
	Since  time.Time       `json:"since,omitzero"`
	Resume *pairing.Resume `json:"r"`
	pairing.Journal
	// Amended says that the late events of the frames before were paired.
	Amended bool           `json:"am,omitempty"`
	Late    []*model.Event `json:"l,omitempty"`
}
