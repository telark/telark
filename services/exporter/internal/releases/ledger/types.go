package ledger

import (
	"io"
	"os"
	"sync"
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

type Options struct {
	// MaxBytes and Retention are no limit at zero.
	MaxBytes  int64
	Retention time.Duration
	// Floor is the history a full disk never costs: the ledger is full instead.
	Floor        time.Duration
	SegmentBytes int64
	// Extra and Drop run inside the ledger's critical section and must not call it.
	Extra func() int64
	// Drop gets the time of the oldest entry kept: everything of the days before it can go.
	Drop func(through time.Time) error
}

type Ledger struct {
	mu     sync.Mutex
	dir    string
	opts   Options
	lock   *os.File
	head   head
	sealed []segment
	// open is meaningful only while file is set.
	open    segment
	file    *os.File
	sealing bool
	pruned  uint64
	dropDue bool
	layout  uint64
	closed  bool
	failed  error
	opened  time.Time
	damages []*damage
	// kept are the files set aside as damaged, with their sizes.
	kept map[string]int64
	// lent is what erases took of the reserve at most: their bytes since the last entry that needed room.
	lent int64
}

type head struct {
	Seq  uint64 `json:"seq"`
	Hash string `json:"hash"`
}

// diskHead also says where the open segment starts, in case the one before it is lost.
type diskHead struct {
	head
	From head `json:"from,omitzero"`
}

type manifest struct {
	First  uint64    `json:"first"`
	Last   uint64    `json:"last"`
	Prev   string    `json:"prev"`
	Hash   string    `json:"hash"`
	Count  int       `json:"count"`
	SHA256 string    `json:"sha256"`
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	// Pruned is the last entry a prune entry in here covers.
	Pruned uint64 `json:"pruned,omitempty"`
	// Epoch is the highest erase epoch in here, and Erased are the markers, which have to outlive the segment.
	Epoch  uint64            `json:"epoch,omitempty"`
	Erased []releases.Marker `json:"erased,omitempty"`
}

// Markers are the erase markers of each object, without those another one includes.
type Markers map[object][]releases.Marker

type object struct {
	group, resource, namespace, name string
}

type name struct {
	day   time.Time
	index int
}

type segment struct {
	name name
	meta manifest
	size int64
	// gone means that only the manifest is there.
	gone bool
	// damage is set for a segment whose meta covers just what can still be read of it.
	damage *damage
}

// damage is a row of the list that brings a damaged file through a restart.
type damage struct {
	model.Damage
	Segment string   `json:"segment,omitempty"`
	Plain   bool     `json:"plain,omitempty"`
	Valid   manifest `json:"valid"`
	Next    head     `json:"next"`
	// Run is when the ledger was opened that found it, and At when it did.
	Run  time.Time `json:"run"`
	At   time.Time `json:"at"`
	Told bool      `json:"told"`
}

// probe is what can be read of a segment file. known means that it holds the entry asked for.
type probe struct {
	valid manifest
	size  int64
	known bool
	plain bool
	// last is the highest entry seen behind the damage.
	last uint64
	lent int64
}

type files struct {
	name                  name
	plain, gzip, manifest bool
}

type batch struct {
	prev    head
	at      time.Time
	lines   []head
	sizes   []int64
	entries []model.Entry
	data    []byte
}

type visit func(e model.Entry, hash string, size int) error

type segmentReader struct {
	io.Reader
	file *os.File
}

type snapshot struct {
	layout uint64
	head   head
	files  []files
	open   segment
	file   *segmentReader
	// damages are copies: another reader can add to the ones of the ledger.
	damages []*damage
}
