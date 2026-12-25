package applications

import (
	"sync"

	"github.com/telark/telark/services/discovery/internal/coordination"
)

var (
	coordBundle  *coordination.CoordinationBundle
	coordReplica string
	coordMu      sync.RWMutex
)

func SetCoordinationBundle(bundle *coordination.CoordinationBundle, replicaID string) {
	coordMu.Lock()
	defer coordMu.Unlock()
	coordBundle = bundle
	coordReplica = replicaID
}

func getCoordinationBundle() (*coordination.CoordinationBundle, string) {
	coordMu.RLock()
	defer coordMu.RUnlock()
	return coordBundle, coordReplica
}
