package ledger

import (
	"io"
	"os"
	"sync"
	"time"

	"github.com/telark/telark/services/exporter/internal/releases/model"
)

type Options struct {
	// MaxBytes and Retention are no limit at zero.
	MaxBytes     int64
	Retention    time.Duration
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
}

type head struct {
	Seq  uint64 `json:"seq"`
	Hash string `json:"hash"`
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
}

type name struct {
	day   time.Time
	index int
}

type segment struct {
	name name
	meta manifest
	size int64
}

type files struct {
	name                  name
	plain, gzip, manifest bool
}

type batch struct {
	prev  head
	at    time.Time
	lines []head
	data  []byte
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
}
