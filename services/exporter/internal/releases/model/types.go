package model

import (
	"time"

	"github.com/telark/telark/internal/releases"
)

// Event is what is kept of one audit event; the bodies it was read from are dropped in the decoder.
type Event struct {
	ID          string `json:"id"`
	Input       string `json:"in"`
	Importer    string `json:"by,omitempty"`
	Verb        string `json:"vb"`
	Code        int    `json:"cd"`
	User        string `json:"us"`
	Via         string `json:"via,omitempty"`
	Agent       string `json:"ua,omitempty"`
	Manager     string `json:"fm,omitempty"`
	Group       string `json:"g,omitempty"`
	Resource    string `json:"r"`
	Subresource string `json:"sub,omitempty"`
	Namespace   string `json:"ns"`
	Name        string `json:"n,omitempty"`
	// Generated is set when the name is the API server's choice, read from its answer: the request had none.
	Generated     bool      `json:"gn,omitempty"`
	ObjectUID     string    `json:"ou,omitempty"`
	ObjectVersion string    `json:"ov,omitempty"`
	UID           string    `json:"u,omitempty"`
	Version       string    `json:"v,omitempty"`
	Gone          bool      `json:"gone,omitempty"`
	DeletedAt     time.Time `json:"dt,omitzero"`
	Items         []Item    `json:"items,omitempty"`
	ItemsCut      bool      `json:"cut,omitempty"`
	DryRun        bool      `json:"dry,omitempty"`
	Policy        *Policy   `json:"pol,omitempty"`
	Container     string    `json:"ctr,omitempty"`
	// Truncated is set when the API server cut the bodies off before it sent the event.
	Truncated bool      `json:"tr,omitempty"`
	Received  time.Time `json:"rt"`
	Stage     time.Time `json:"st"`
}

// Access is one exec or attach session, told once it closed. It holds nothing of the command.
type Access struct {
	ID          string `json:"id"`
	Input       string `json:"in"`
	Importer    string `json:"by,omitempty"`
	User        string `json:"us"`
	Via         string `json:"via,omitempty"`
	Subresource string `json:"sub"`
	Namespace   string `json:"ns"`
	Pod         string `json:"p"`
	// Container is empty when the request named none.
	Container string    `json:"ctr,omitempty"`
	Start     time.Time `json:"s"`
	End       time.Time `json:"e"`
}

// Item is one object of a bulk delete, as it was listed just before its deletion.
type Item struct {
	Name        string `json:"n,omitempty"`
	UID         string `json:"u"`
	Version     string `json:"v"`
	Terminating bool   `json:"tm,omitempty"`
}

// Policy holds what the admission policy recorded. Digits has one bit set per base-4 digit seen at each position.
type Policy struct {
	Old     string `json:"old"`
	UID     string `json:"u,omitempty"`
	Same    bool   `json:"same,omitempty"`
	Retried bool   `json:"re,omitempty"`
	Digits  []byte `json:"dg,omitempty"`
}

type Entry struct {
	Seq     uint64           `json:"seq"`
	Type    string           `json:"t"`
	At      time.Time        `json:"at"`
	Record  *releases.Record `json:"rec,omitempty"`
	Event   *Event           `json:"ev,omitempty"`
	Access  *Access          `json:"ac,omitempty"`
	Verdict *Verdict         `json:"vd,omitempty"`
	Gap     *Gap             `json:"gap,omitempty"`
	Count   *Count           `json:"cnt,omitempty"`
	Genesis *Genesis         `json:"gen,omitempty"`
	Input   *Input           `json:"inp,omitempty"`
	Erase   *Erase           `json:"er,omitempty"`
	Prune   *Prune           `json:"pr,omitempty"`
	Period  *Period          `json:"pd,omitempty"`
	// Damage says more about a gap of kind GapDamaged.
	Damage   *Damage   `json:"dmg,omitempty"`
	Recovery *Recovery `json:"rcv,omitempty"`
}

// Verdict is the final word on one row: a write, or an audit event whose write was never seen.
// Record and Event are set only when the chain holds no entry of their own for them.
type Verdict struct {
	Row        string           `json:"row"`
	Write      uint64           `json:"w,omitempty"`
	Audit      string           `json:"a,omitempty"`
	Outcome    string           `json:"o"`
	Basis      string           `json:"b,omitempty"`
	Author     string           `json:"by,omitempty"`
	Via        string           `json:"via,omitempty"`
	Requester  string           `json:"req,omitempty"`
	Candidates []string         `json:"c,omitempty"`
	File       bool             `json:"f,omitempty"`
	Notes      []string         `json:"nt,omitempty"`
	Cause      string           `json:"why,omitempty"`
	Record     *releases.Record `json:"rec,omitempty"`
	Event      *Event           `json:"ev,omitempty"`
}

type Gap struct {
	Kind      string    `json:"k"`
	Producer  string    `json:"p,omitempty"`
	Group     string    `json:"g,omitempty"`
	Resource  string    `json:"r,omitempty"`
	Namespace string    `json:"ns,omitempty"`
	Name      string    `json:"n,omitempty"`
	UID       string    `json:"u,omitempty"`
	From      string    `json:"fv,omitempty"`
	To        string    `json:"tv,omitempty"`
	Start     time.Time `json:"s,omitzero"`
	End       time.Time `json:"e,omitzero"`
	Lost      uint64    `json:"lost,omitempty"`
	// Record is the number of the one record a gap stands for.
	Record uint64 `json:"sq,omitempty"`
	// Audit is the ID a gap of kind GapDuplicate is about: several events came with it.
	Audit string `json:"a,omitempty"`
}

// Count stands for the status-only writes of one object, author and outcome in one hour.
type Count struct {
	Group     string    `json:"g,omitempty"`
	Resource  string    `json:"r"`
	Namespace string    `json:"ns"`
	Name      string    `json:"n"`
	UID       string    `json:"u"`
	Author    string    `json:"by,omitempty"`
	Outcome   string    `json:"o"`
	File      bool      `json:"f,omitempty"`
	Writes    int       `json:"c"`
	First     string    `json:"fv"`
	Last      string    `json:"lv"`
	From      time.Time `json:"s"`
	To        time.Time `json:"e"`
}

type Genesis struct {
	Version string `json:"v"`
	Cluster string `json:"cl"`
}

type Input struct {
	Name     string    `json:"n"`
	Position time.Time `json:"pos,omitzero"`
	Events   int       `json:"c,omitempty"`
	Skipped  int       `json:"sk,omitempty"`
	// Unmatched events claimed no write the watch saw; most are no-ops, but nothing in them says so.
	Unmatched int    `json:"um,omitempty"`
	Error     string `json:"err,omitempty"`
}

type Erase struct {
	By     string `json:"by"`
	Reason string `json:"why"`
	Select string `json:"sel"`
	Values int    `json:"c"`

	Markers []releases.Marker `json:"m"`
}

// Damage is a file that can no longer be read as it was written. Nothing here says why.
type Damage struct {
	File string `json:"f"`
	// Kept is the name the file is kept under, if a new one took its place.
	Kept    string `json:"k,omitempty"`
	Missing bool   `json:"gone,omitempty"`
	// FirstSeq to LastSeq are the entries that cannot be read, if any.
	FirstSeq uint64 `json:"fs,omitempty"`
	LastSeq  uint64 `json:"ls,omitempty"`
	// LastHash is the last valid hash before the damage. The entry after NextSeq is chained to NextHash.
	LastHash string    `json:"lh,omitempty"`
	NextSeq  uint64    `json:"ns,omitempty"`
	NextHash string    `json:"nh,omitempty"`
	Start    time.Time `json:"s,omitzero"`
	End      time.Time `json:"e"`
}

// Period is a time without stored values because of one key. One that was still open when it was told is told again at its
// End, under the same ID.
type Period struct {
	ID string `json:"id"`
	// Key is empty if the file that names both keys was the problem.
	Key   string `json:"key,omitempty"`
	State string `json:"why"`
	// FoundID is the ID of the key found instead, which is not secret.
	FoundID string    `json:"kid,omitempty"`
	Start   time.Time `json:"s"`
	// Exact is false if it began before Start, nobody knows when.
	Exact bool      `json:"x,omitempty"`
	End   time.Time `json:"e,omitzero"`
}

type Recovery struct {
	File  string `json:"f"`
	Bytes int64  `json:"c"`
}

type Prune struct {
	Reason   string    `json:"why"`
	FirstSeq uint64    `json:"fs"`
	LastSeq  uint64    `json:"ls"`
	LastHash string    `json:"lh"`
	From     time.Time `json:"s"`
	To       time.Time `json:"e"`
	Archived bool      `json:"ar"`
	// Damaged says that a gap told before which of these entries could not be read.
	Damaged bool `json:"dmg,omitempty"`
	// Markers are those of the pruned entries: they go on in here.
	Markers []releases.Marker `json:"m,omitempty"`
}
