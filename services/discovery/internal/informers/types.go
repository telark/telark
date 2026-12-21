package informers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	applicationmodel "github.com/telark/telark/internal/api/resources/application"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

type pendingSnapshots struct {
	Generation  int                                    `json:"gen"`
	ContentHash string                                 `json:"hash"`
	Snapshots   []applicationmodel.ApplicationSnapshot `json:"snaps"`
}

type snapshotManifestFn func(
	ctx context.Context,
	snapshotID string,
	scope string,
	namespace string,
	generation int,
) ([]unstructured.Unstructured, error)

type encodedEntry struct {
	obj *unstructured.Unstructured
	raw json.RawMessage
}

type nsPrewarm struct {
	timer   *time.Timer
	gen     uint64
	since   time.Time
	running bool
	rerun   bool
	apps    map[string]struct{}
}

type reconcilePass struct {
	pipe     redis.Pipeliner
	appName  string
	live     map[string]string
	recorded map[string]string
	postGen  int
}
