package releases

import "time"

type Record struct {
	Kind      string      `json:"k"`
	Producer  string      `json:"p"`
	Seq       uint64      `json:"s"`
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

type Change struct {
	Path string `json:"p"`
	Op   string `json:"o"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
}

// Value travels beside the ledger entry and is stored apart from it, so it can be erased.
type Value struct {
	Hash string `json:"h"`
	Key  []byte `json:"k"`
	Data string `json:"d"`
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
	secret  bool
	changes []Change
	values  []Value
	cut     bool
}
