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
	opts     Options
	started  time.Time
	now      time.Time
	position time.Time
	first    time.Time
	heard    time.Time
	// delivered is the time of the newest watch record: a stream is behind it, never behind the clock.
	delivered time.Time
	silent    bool
	loading   bool
	// earlier is set while loading what the last engine had taken before it said where to resume.
	earlier bool
	// marked is how far writes were judged. After a restart it stays there until the audit input had its time.
	marked time.Time
	// final is the time up to which the last engine had written its last word on each write.
	final time.Time
	// last is the newest ledger entry taken, and lows the lowest one that can hold something of an hour.
	last uint64
	lows map[int64]uint64
	// ids are the events held: an input sends one again, and a file repeats what a webhook sent.
	ids map[string]time.Time
	// audits are the audit IDs of these events, and sessions those of every access entry the ledger holds.
	audits    map[string]time.Time
	sessions  map[string][]session
	overload  period
	scope     map[string]struct{}
	excluded  map[string]struct{}
	producers map[string]*producer
	streams   map[streamKey]*stream
	groups    map[objectKey]*group
	due       queue
	kept      queue
	counts    map[countKey]*model.Count
	// recounts are status-only writes in a stored count that the stream will repeat.
	recounts map[countSlot]int
	// judged are the writes let go of, by the hour that happened in: a slow producer may still tell one again.
	judged   map[int64]map[string]struct{}
	loaded   map[string]*model.Verdict
	gapsSeen map[string]time.Time
	// outside are events of what is not watched, as long as a record that says it is may be on its way.
	outside []*model.Event
	// unstored are the events taken since the journal last asked, of those the ledger has no entry of.
	unstored []*model.Event
	// late are the events a replay was made for.
	late      []*model.Event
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
	// ahead are stored records past seq: the stream will repeat them, and what is missing before them.
	ahead map[uint64]*releases.Record
	// broken are the periods in which records of this producer are missing.
	broken []period
	// heard is the first Tick after the newest record came in, zero until then.
	heard time.Time
}

type stream struct {
	tips map[string]tip
	// states are the last ones of each object that changed lately, the oldest first. A tip is the newest.
	states map[string][]state
	// ended are the UIDs a producer saw go, vanished those a gap says are gone. None comes back, whatever is told later.
	ended    map[string]time.Time
	vanished map[string]time.Time
	// unsure are the names with states not looked through yet for an object that went unseen, and the time of the first one.
	unsure map[string]time.Time
	feeds  map[string]*feed
	// past are the feeds a producer ended with a new list, which can still explain an older gap.
	past  map[string][]feed
	first time.Time
	// initial is the list nothing was compared with, as long as one made before it may still come in.
	initial *opening
	gaps    []period
	// unwatched are the versions, and the new objects, that only the list after a gap showed.
	unwatched map[string]period
	opens     []*opening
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
	Requester   string    `json:"r,omitempty"`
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
	seq      uint64
	at       time.Time
	period   period
	objects  map[string]releases.Object
	// before is what was known of the objects until the list.
	before   map[string]tip
	complete bool
	// preceded lists came in before one made earlier.
	preceded bool
	// told are the objects a gap up to this list tells of.
	told map[string]struct{}
}

// state is what is known of an object from a time on, and which list showed it.
type state struct {
	tip

	gone bool
	list *opening
}

type group struct {
	key    objectKey
	base   map[string]*known
	writes []*write
	events []*event
	issued map[string]string
	// lost are the told rows of versions that only the list after a gap showed: being listed does not take them back.
	lost map[string]struct{}
	// held is the end of the watch gap the object went in: until then a request may still say who deleted it.
	held time.Time
	// counted are periods with status-only writes of which a replay knows no more than their number.
	counted []period
}

// known holds what was learned of one UID before the writes the group still keeps.
type known struct {
	versions  map[string]time.Time
	ending    bool
	deleted   bool
	requester string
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
	record  *releases.Record
	stored  *model.Verdict
	telling Telling
	// past writes were let go of before a restart, counted ones are in a stored count: both only explain others.
	past    bool
	counted bool
}

// Telling is what tells whether the values of another producer's record of the same write are still to store.
type Telling struct {
	// Ref is one of the values the last entry names. All of them have the same key.
	Ref string
	// Epoch is the one of the first record: an erase since then took its values.
	Epoch uint64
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

// session is what is kept of an access entry: enough to tell the same one again from another one with its audit ID.
type session struct {
	Key string    `json:"k"`
	At  time.Time `json:"at"`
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
	past    bool
	taken   *write
	// picked is set when a loose claim took the event: another write may still be the one it made.
	picked bool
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

// Resume is where a new engine goes on. It has to be stored after the entries of the last Tick, and before a source is told
// that its records and events were taken.
type Resume struct {
	// Floor is the lowest ledger entry a new engine has to pair again, Seq the newest one taken.
	Floor     uint64     `json:"floor"`
	Seq       uint64     `json:"seq"`
	Held      time.Time  `json:"held,omitzero"`
	First     time.Time  `json:"first,omitzero"`
	Position  time.Time  `json:"pos,omitzero"`
	Heard     time.Time  `json:"heard,omitzero"`
	Marked    time.Time  `json:"marked,omitzero"`
	Silent    bool       `json:"silent,omitempty"`
	Overload  Span       `json:"over,omitzero"`
	Producers []Position `json:"p,omitempty"`
	Opens     []Open     `json:"o,omitempty"`
	// Outside are events of namespaces left out, which a scope still on its way may take in.
	Outside []*model.Event `json:"out,omitempty"`
}

type Span struct {
	Start time.Time `json:"s,omitzero"`
	End   time.Time `json:"e,omitzero"`
}

// Position is how far one producer's records were taken.
type Position struct {
	Producer string               `json:"p"`
	Seq      uint64               `json:"s"`
	At       time.Time            `json:"at"`
	Through  []releases.StreamPos `json:"thru,omitempty"`
}

// Open is a new list not compared yet.
type Open struct {
	Producer  string `json:"p"`
	Group     string `json:"g,omitempty"`
	Resource  string `json:"r"`
	Namespace string `json:"ns"`
	Span      Span   `json:"t"`
}

// Journal is what the engine took and the ledger holds no entry of, in the order it was taken, back to OpenSince.
type Journal struct {
	Writes []*releases.Record `json:"w,omitempty"`
	Events []*model.Event     `json:"e,omitempty"`
}

// Index is what the ledger says up to Seq, for a restart that does not read all of it.
type Index struct {
	Format  int                 `json:"format"`
	Seq     uint64              `json:"seq"`
	Hash    string              `json:"hash"`
	Scope   *releases.Scope     `json:"sc,omitempty"`
	Streams []indexStream       `json:"st,omitempty"`
	Broken  map[string][]Span   `json:"br,omitempty"`
	Starts  map[string]deletion `json:"ds,omitempty"`
	// Sessions are by audit ID.
	Sessions map[string][]session `json:"ac,omitempty"`
}

type indexStream struct {
	Group     string               `json:"g,omitempty"`
	Resource  string               `json:"r"`
	Namespace string               `json:"ns"`
	First     time.Time            `json:"first,omitzero"`
	Tips      map[string]tip       `json:"tips,omitempty"`
	Feeds     map[string]indexFeed `json:"feeds,omitempty"`
}

type indexFeed struct {
	Opened  time.Time `json:"o"`
	Through time.Time `json:"t"`
	Closed  bool      `json:"c,omitempty"`
}

// deletion is the start of one: its verdict, which names no object, says who asked for it.
type deletion struct {
	Row       string `json:"row"`
	Group     string `json:"g,omitempty"`
	Resource  string `json:"r"`
	Namespace string `json:"ns"`
	Name      string `json:"n"`
}

// Loader builds an engine from ledger entries, given in their order.
type Loader struct {
	engine  *Engine
	from    *Resume
	journal Journal
	floor   uint64
	begun   bool
	applied bool
	counts  []*model.Count
	// late are the counts stored after the Resume.
	late   map[*model.Count]bool
	starts map[string]deletion
	gaps   map[string]struct{}
	replay *window
}

// window is what a replay looks at: the objects some late events name, for the time around them.
type window struct {
	span    period
	objects map[objectKey]struct{}
	// streams are those of the objects, and true where an event names none, so that any may be meant.
	streams map[streamKey]bool
	uids    map[string]struct{}
	// audits are the audit IDs of the late events.
	audits map[string]struct{}
}

type countSlot struct {
	object objectKey
	uid    string
	hour   int64
}
