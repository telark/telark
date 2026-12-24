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
	checking sync.Mutex
	// resumed and loaded say that the periods and the IDs were read from the volume.
	resumed bool
	loaded  bool

	mu    sync.Mutex
	known ids
	// held are the value keys the exporter has, and refused is one it found in their place.
	held    []string
	refused string
	// value and hash stop every value. record and seal are what records tell of the hashing and the value key of discovery.
	value  Problem
	hash   Problem
	record Problem
	seal   Problem
	// matched and sealed are the first record made with the right key since the last one that was not.
	matched time.Time
	sealed  time.Time
	// valueSeen, hashSeen and recordSeen say what this process saw work: only then the start of a problem is known.
	valueSeen  bool
	hashSeen   bool
	recordSeen bool
	periods    []Period
	// unsaved says that the volume does not have the periods as they are.
	unsaved bool
	warned  bool
	// told is the last text logged, so that each is logged once.
	told string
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
	// Since is when values were no longer stored because of this key, and at the latest that if it is not Exact.
	Since time.Time
	Exact bool
	text  string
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
}

type ids struct {
	Value string `json:"value,omitempty"`
	Hash  string `json:"hash,omitempty"`
}
