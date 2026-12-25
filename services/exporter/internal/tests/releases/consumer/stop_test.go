package consumer_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	kinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
	"github.com/telark/telark/services/exporter/internal/releases/model"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/watch"
)

// timedOut is a Valkey whose answer never comes, whether it stored the batch or not.
type timedOut struct {
	*recorder.Valkey

	stores bool
}

func (s timedOut) Send(ctx context.Context, entries []string) error {
	if s.stores {
		return errors.Join(s.Valkey.Send(ctx, entries), os.ErrDeadlineExceeded)
	}
	return os.ErrDeadlineExceeded
}

var configMaps = kinformers.Stream{Resource: schema.GroupVersionResource{Version: "v1", Resource: resource}, Namespace: namespace}

func cart(version string) *unstructured.Unstructured {
	u := &unstructured.Unstructured{Object: map[string]any{"data": map[string]any{"v": version}}}
	u.SetAPIVersion("v1")
	u.SetKind("ConfigMap")
	u.SetName(object)
	u.SetNamespace(namespace)
	u.SetUID(types.UID(uid))
	u.SetResourceVersion(version)
	return u
}

func (w *world) sink() *recorder.Valkey {
	w.t.Helper()
	client := redis.NewClient(&redis.Options{Addr: w.valkey.Addr(), MaxRetries: -one})
	w.t.Cleanup(func() { w.must(client.Close()) })
	return recorder.NewValkey(client)
}

// discover is a discovery that started and sent its first list.
func (w *world) discover(producer string, when time.Time, version string) *recorder.Recorder {
	w.t.Helper()
	r := recorder.New(recorder.Options{
		Producer: producer, SigningKey: signingKey, Started: when,
		Apps:    func(*unstructured.Unstructured) []string { return []string{"web"} },
		Created: func(string) time.Time { return time.Time{} },
	})
	r.SetKeys([]byte("key"), nil)
	r.Scope(releases.Scope{Resources: []string{resource}}, when)
	r.Listed(configMaps, []*unstructured.Unstructured{cart(version)}, version, when)
	r.Flush(w.t.Context(), w.sink())
	return r
}

func TestAStopWithATimedOutBatchIsAGap(t *testing.T) {
	t.Parallel()
	for name, stores := range map[string]bool{"stored": true, "not stored": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t)
			to := w.sink()
			r := w.discover(first, t0, v10)
			w.cycle(at(time.Second))
			r.Event(configMaps, watch.Modified, cart(v11), at(time.Minute))
			r.Flush(t.Context(), timedOut{Valkey: to, stores: stores})
			next := w.discover(second, at(time.Hour), v12)
			next.Event(configMaps, watch.Modified, cart(v13), at(two*time.Hour))
			next.Progress(at(two * time.Hour))
			next.Flush(t.Context(), to)
			for i := range hours {
				w.cycle(at(two*time.Hour + time.Duration(i)*time.Hour))
			}
			gaps := w.gaps(model.GapRestart)
			from := t0
			if stores {
				from = at(time.Minute)
			}
			if len(gaps) != one || !gaps[none].Start.Equal(from) || !gaps[none].End.Equal(at(time.Hour)) {
				t.Errorf("gaps = %+v, want one from %s", gaps, from)
			}
		})
	}
}
