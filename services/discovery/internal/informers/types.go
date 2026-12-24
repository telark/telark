package informers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/telark/telark/internal/api/logger"
	applicationmodel "github.com/telark/telark/internal/api/resources/application"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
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

// keyTexts is what the files held when the keys in use were loaded.
type keyTexts struct {
	hashText, current, previous string
}

type keySet struct {
	keyTexts

	hash   []byte
	values *releases.Keys
}

// keyWatch takes over what changes in the key directories. told is the last reason logged for each
// of the two, empty for a usable one.
type keyWatch struct {
	from *Recording
	to   *recorder.Recorder
	lg   *logger.CustomLogger
	used keySet
	told [2]string
}

type reconcilePass struct {
	pipe     redis.Pipeliner
	appName  string
	live     map[string]string
	recorded map[string]string
	postGen  int
}
