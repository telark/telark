package keys

import (
	"sync"
	"time"

	corev1 "k8s.io/client-go/kubernetes/typed/core/v1"
)

type Config struct {
	// Dir is on the exporter volume and holds the IDs of the keys, which are not secret.
	Dir     string
	Secrets corev1.SecretInterface
	// ValueSecret and HashSecret are the Secrets Telark fills. Empty: the user's own, which is never written.
	ValueSecret string
	HashSecret  string
	// ValueKeyDir is where the user's own value key is mounted. Their hashing key is not: only the records name it.
	ValueKeyDir string
	SigningKey  string
	// Version is the running version of Telark. A development build has no tag to link to.
	Version string
}

// Keeper says whether release values may be stored. Any goroutine can call it.
type Keeper struct {
	cfg Config
	// checking lets one Check run at a time.
	checking chan struct{}
	// resumed and loaded say that the periods and the IDs were read from the volume.
	resumed bool
	loaded  bool

	mu    sync.Mutex
	known ids
	// held are the value keys the exporter has.
	held []string
	// asked is when a record last asked for a check.
	asked time.Time
	// value and hash stop every value. What records tell of the keys of discovery is in facts.
	value Problem
	hash  Problem
	// valueSeen and hashSeen say what this process saw work: only then the start of a problem is known.
	valueSeen bool
	hashSeen  bool
	periods   []Period
	// rights are the times of the last record made with the right key, by the name of the key.
	rights map[string]time.Time
	// facts are what each producer told of its keys, and heard is the time of its last record.
	facts map[string]map[string]Fact
	heard map[string]time.Time
	// unsaved says that the volume does not have the periods as they are.
	unsaved bool
	warned  bool
	// logged is the last text, so that each is logged once.
	logged string
}

// Problem is why values are not stored. Without a State there is none.
type Problem struct {
	// Key is empty for the file that names both keys.
	Key   string
	State string
	// Secret is empty for the user's own, whose name only the chart knows.
	Secret  string
	KnownID string
	FoundID string
	// Since is when values were no longer stored because of this key, and at the latest that if it is not Exact. It is zero
	// if only records without values told of the problem.
	Since time.Time
	Exact bool
	text  string
	// last is the record that told of the problem, if one did.
	last time.Time
}

// Period is a time without values because of one key. The ledger can get it twice, at its start and with its End, under one ID.
type Period struct {
	ID      string    `json:"id"`
	Key     string    `json:"key,omitempty"`
	State   string    `json:"state"`
	FoundID string    `json:"found,omitempty"`
	Start   time.Time `json:"start"`
	// Exact is false if it began before Start, nobody knows when.
	Exact bool      `json:"exact,omitempty"`
	End   time.Time `json:"end,omitzero"`
	// Told says that the ledger has the start.
	Told bool `json:"told,omitempty"`
	// Unsure is a period since a value sealed with a key the exporter does not know yet. It is offered once that is a problem.
	Unsure bool `json:"unsure,omitempty"`
	// Done says that the ledger has the end. The last one of a key is kept, for records that come late or again.
	Done bool `json:"done,omitempty"`
	// Broken is a Secret without the right key, and Back is when it had it again.
	Broken bool      `json:"broken,omitempty"`
	Back   time.Time `json:"back,omitzero"`
	// Wrong is the last record made with another key or without one. Right is the first with the right key since.
	Wrong   time.Time  `json:"wrong,omitzero"`
	Right   time.Time  `json:"right,omitzero"`
	Unknown []Sighting `json:"unknown,omitempty"`
}

type file struct {
	Periods []Period                   `json:"periods"`
	Rights  map[string]time.Time       `json:"rights,omitempty"`
	Facts   map[string]map[string]Fact `json:"facts,omitempty"`
}

// Fact is a key a producer had, and its last record with it.
type Fact struct {
	ID string    `json:"id,omitempty"`
	At time.Time `json:"at"`
	// Doubt is since when a value key can be a rotation the exporter is behind with. It is zero once that key is wrong.
	Doubt time.Time `json:"doubt,omitzero"`
}

// Sighting is a value key the exporter does not have, and the first record with it.
type Sighting struct {
	ID string    `json:"id,omitempty"`
	At time.Time `json:"at"`
}

type ids struct {
	Value string `json:"value,omitempty"`
	Hash  string `json:"hash,omitempty"`
}
