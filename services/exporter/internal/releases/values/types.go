package values

import (
	"os"
	"sync"
	"time"
)

type Store struct {
	mu     sync.Mutex
	dir    string
	lock   *os.File
	days   []*day
	closed bool
}

type day struct {
	date  time.Time
	size  int64
	index map[key]int64
}

// key is half a SHA-256: a year of values stays small in memory, and still no two of them collide.
type key [keyBytes]byte
