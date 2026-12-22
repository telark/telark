package pairing

import (
	"time"

	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/services/exporter/internal/releases/model"
)

type Options struct {
	// Live is set when an audit input is configured; without one no write can be checked.
	Live bool
	// Replay is set when stored entries are paired again: status-only writes are then not all there.
	Replay  bool
	Wait    time.Duration
	Silence time.Duration
	Lag     time.Duration
	Skew    time.Duration
	Keep    time.Duration
	Stale   time.Duration
	MaxKeys int
}

// Engine pairs watch records with audit events. It does no I/O and reads no clock: time comes with each call.
type Engine struct {
	opts      Options
	started   time.Time
	now       time.Time
	position  time.Time
	first     time.Time
	heard     time.Time
	silent    bool
	loading   bool
	overload  period
	scope     map[string]struct{}
	excluded  map[string]struct{}
	producers map[string]*producer
	streams   map[streamKey]*stream
	groups    map[objectKey]*group
	due       queue
	counts    map[countKey]*model.Count
	counted   map[countKey]struct{}
	loaded    map[string]string
	gapsSeen  map[string]struct{}
	order     int
	keys      int
	unmatched int
	out       []model.Entry
}

type streamKey struct {
	Group     string
	Resource  string
	Namespace string
}

type objectKey struct {
	stream streamKey
	name   string
}

type countKey struct {
	object  objectKey
	uid     string
	author  string
	outcome string
	file    bool
	hour    int64
}

type producer struct {
	seq uint64
	at  time.Time
	// broken is when records of this producer were last missing.
	broken time.Time
}

type stream struct {
	tips  map[string]tip
	feeds map[string]*feed
	first time.Time
	gaps  []period
	opens []*opening
	// waiting events are looked at again once the watch has surely passed them.
	waiting []*event
	// nameless creates and bulk deletes belong to no single object, so any write of their kind may take one.
	nameless []*event
	bulk     []*event
}

// tip is the newest version of an object the watch is known to have delivered.
type tip struct {
	UID         string    `json:"u"`
	Version     string    `json:"v"`
	Terminating bool      `json:"t,omitempty"`
	At          time.Time `json:"at"`
}

// feed is how far one producer's stream has come.
type feed struct {
	opened  time.Time
	through time.Time
	closed  bool
}

type period struct {
	start time.Time
	end   time.Time
}

// opening is a new list whose differences wait until every other producer had the time to explain them.
type opening struct {
	kind     string
	producer string
	key      streamKey
	period   period
	objects  map[string]releases.Object
	complete bool
}

type group struct {
	key    objectKey
	base   map[string]*known
	writes []*write
	events []*event
	issued map[string]string
}

// known holds what was learned of one UID before the writes the group still keeps.
type known struct {
	versions map[string]time.Time
	ending   bool
	deleted  bool
}

type write struct {
	at          time.Time
	seq         uint64
	order       int
	uid         string
	version     string
	event       string
	links       []link
	link        link
	marked      bool
	terminating bool
	deleteStart bool
	doubt       bool
	frozen      bool
	result      model.Verdict
	// record is kept only for a write the chain has no entry of: one that changed nothing but status.
	record *releases.Record
}

// link is how one producer saw a write follow the version before it.
type link struct {
	previous    string
	statusOnly  bool
	versionOnly bool
	skipped     bool
	bumped      int
	manager     releases.Manager
}

type event struct {
	*model.Event
	group   *group
	order   int
	uid     string
	item    *model.Item
	kind    kind
	flagged bool
	noop    bool
	stored  bool
	taken   *write
}

type kind int

type claim struct {
	event *event
	level level
	basis string
	note  string
}

type level int

type row struct {
	id      string
	verdict model.Verdict
	write   *write
}

type due struct {
	at    time.Time
	group *group
}

type queue []due

// decision holds one evaluation of a group.
type decision struct {
	engine  *Engine
	group   *group
	stream  *stream
	mark    time.Time
	names   map[string]map[string]struct{}
	orphans map[string][]*event
	index   index
	claims  map[*write][]claim
	taken   map[*event]*write
	picks   map[*write]*event
	missing map[string]map[string][]*event
	rows    []row
}

type index struct {
	version map[string][]*event
	old     map[string][]*event
	uid     map[string][]*event
	loose   []*event
}
