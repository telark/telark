package releases

import (
	"reflect"
	"regexp"
	"time"
)

type Record struct {
	Contract  uint64      `json:"cv"`
	Kind      string      `json:"k"`
	Producer  string      `json:"p"`
	Seq       uint64      `json:"s"`
	Epoch     uint64      `json:"ep,omitempty"`
	HashKeyID string      `json:"hk,omitempty"`
	At        time.Time   `json:"at"`
	Group     string      `json:"g,omitempty"`
	Resource  string      `json:"r,omitempty"`
	Namespace string      `json:"ns,omitempty"`
	Reason    string      `json:"why,omitempty"`
	Since     time.Time   `json:"since,omitzero"`
	Lost      uint64      `json:"lost,omitempty"`
	Last      bool        `json:"last,omitempty"`
	Write     *Write      `json:"w,omitempty"`
	Objects   []Object    `json:"objs,omitempty"`
	Through   []StreamPos `json:"thru,omitempty"`
	Values    []Value     `json:"vals,omitempty"`
	Scope     *Scope      `json:"sc,omitempty"`
	Policy    *Policy     `json:"pol,omitempty"`
}

// Scope is what discovery watches; anything else in the audit log has no counterpart to look for.
type Scope struct {
	Resources []string `json:"r"`
	Excluded  []string `json:"x,omitempty"`
}

// Policy is the observed state of one of the admission policies that make pairing exact.
type Policy struct {
	Name       string `json:"n"`
	Present    bool   `json:"ok"`
	Spec       string `json:"h,omitempty"`
	Generation int64  `json:"gen,omitempty"`
}

type Write struct {
	Name        string    `json:"n"`
	UID         string    `json:"u"`
	Version     string    `json:"v"`
	Previous    string    `json:"pv,omitempty"`
	Event       string    `json:"e"`
	Created     time.Time `json:"ct,omitzero"`
	DeleteStart bool      `json:"ds,omitempty"`
	Terminating bool      `json:"tm,omitempty"`
	StatusOnly  bool      `json:"so,omitempty"`
	VersionOnly bool      `json:"vo,omitempty"`
	Skipped     bool      `json:"sk,omitempty"`
	Truncated   bool      `json:"tr,omitempty"`
	DeletedAt   time.Time `json:"dt,omitzero"`
	Managers    []Manager `json:"m,omitempty"`
	Changes     []Change  `json:"c,omitempty"`
	Fingerprint string    `json:"fp,omitempty"`
	Apps        []string  `json:"a,omitempty"`
}

// Manager is a managedFields entry the write touched; Bumped means the API server moved its time.
type Manager struct {
	Name        string    `json:"n"`
	Operation   string    `json:"o"`
	Subresource string    `json:"s,omitempty"`
	Time        time.Time `json:"t,omitzero"`
	Bumped      bool      `json:"b,omitempty"`
}

// Change names its values by hash, or says why one was not stored. Name is the value that holds the readable path.
type Change struct {
	Path   string `json:"p"`
	Op     string `json:"o"`
	Old    string `json:"old,omitempty"`
	New    string `json:"new,omitempty"`
	Name   string `json:"nm,omitempty"`
	NoOld  string `json:"xold,omitempty"`
	NoNew  string `json:"xnew,omitempty"`
	NoName string `json:"xnm,omitempty"`
}

// Value is always sealed. It travels beside the ledger entry and is stored apart from it, so it can be erased.
type Value struct {
	Hash  string `json:"h"`
	KeyID string `json:"kid"`
	Data  string `json:"box"`
}

// Place is all a value is bound to: it opens nowhere else.
type Place struct {
	Contract  uint64 `json:"cv"`
	Producer  string `json:"p"`
	Seq       uint64 `json:"s"`
	Epoch     uint64 `json:"ep,omitempty"`
	Group     string `json:"g,omitempty"`
	Resource  string `json:"r"`
	Namespace string `json:"ns,omitempty"`
	Name      string `json:"n"`
	UID       string `json:"u"`
	Version   string `json:"v"`
	Path      string `json:"f"`
	Side      string `json:"sd"`
}

// Sealed is what the value store keeps: a value with everything needed to open or erase it.
type Sealed struct {
	Place
	Value
}

// Marker erases a field, or the whole object without a Path, from before Epoch. Without a UID it takes every object of
// that name.
type Marker struct {
	Group     string `json:"g,omitempty"`
	Resource  string `json:"r"`
	Namespace string `json:"ns,omitempty"`
	Name      string `json:"n"`
	UID       string `json:"u,omitempty"`
	Path      string `json:"f,omitempty"`
	Epoch     uint64 `json:"ep"`
}

// Text is a value still in plain form. No other package can read it, and JSON does not see it.
type Text struct {
	change int
	side   string
	text   string
}

type Keys struct {
	current string
	byID    map[string][]byte
}

// Sealing without keys stores nothing. Off drops the values and still seals the names of hidden fields.
type Sealing struct {
	Keys *Keys
	Off  bool
}

// Hiding is what a user hides on top of the built-in rules. Nil adds nothing.
type Hiding struct {
	names    []string
	inside   *regexp.Regexp
	patterns []*regexp.Regexp
}

// header holds the fields that stay the same in every version of the contract.
type header struct {
	Contract  uint64    `json:"cv"`
	Producer  string    `json:"p"`
	Seq       uint64    `json:"s"`
	At        time.Time `json:"at"`
	Group     string    `json:"g"`
	Resource  string    `json:"r"`
	Namespace string    `json:"ns"`
}

type Object struct {
	Name        string `json:"n"`
	UID         string `json:"u"`
	Version     string `json:"v"`
	Terminating bool   `json:"tm,omitempty"`
	Fingerprint string `json:"fp,omitempty"`
}

type StreamPos struct {
	Group     string    `json:"g,omitempty"`
	Resource  string    `json:"r"`
	Namespace string    `json:"ns"`
	Through   time.Time `json:"t"`
}

type Differ struct {
	hashKey []byte
	hiding  *Hiding
	secret  bool
	changes []Change
	texts   []Text
	cut     bool
}

// spot is a field by the path that is recorded and by the one people know.
type spot struct {
	path   string
	plain  string
	hidden bool
	kind   reflect.Type
}
