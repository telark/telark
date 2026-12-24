package informers

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/redis/go-redis/v9"
	apiconstants "github.com/telark/telark/internal/api/constants"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/releases"
	"github.com/telark/telark/internal/releases/recorder"
	"github.com/telark/telark/services/discovery/internal/constants"
	tcfghelper "github.com/telark/telark/services/discovery/internal/helpers/telarkconfig"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// NewRecording fails without the signing key: unsigned records are refused.
func NewRecording(rdb *redis.Client, replicaID string, hiding *releases.Hiding, storeValues bool) (*Recording, error) {
	r := &Recording{
		Replica: replicaID, SigningKey: os.Getenv(apiconstants.EnvEventsSigningKey), HashKeyDir: releases.HashKeyDir,
		ValueKeyDir: releases.ValueKeyDir, ValuesOff: !storeValues, Hiding: hiding, To: recorder.NewValkey(rdb),
	}
	if r.SigningKey == constants.EmptyString {
		return nil, fmt.Errorf(string(constants.ErrReleaseKeyMissing), apiconstants.EnvEventsSigningKey)
	}
	return r, nil
}

// next looks at both directories. A key that is not usable there leaves the one in use in its place. The errors quote
// neither.
func (r *Recording) next(used *keySet) (next keySet, hashErr, valueErr error) {
	next = *used
	text, _, err := releases.ReadKeyDir(r.HashKeyDir)
	var hash []byte
	if err == nil {
		hash, err = releases.LoadHashKey(text, r.SigningKey)
	}
	if err == nil {
		next.hashText, next.hash = text, hash
	}
	hashErr = unusable(r.HashKeyDir, next.hash != nil, err)
	if next.hash == nil {
		return next, hashErr, nil
	}
	current, previous, err := releases.ReadKeyDir(r.ValueKeyDir)
	var values *releases.Keys
	if err == nil {
		values, err = releases.LoadKeys(current, previous, next.hashText, r.SigningKey)
	}
	if err == nil {
		next.current, next.previous, next.values = current, previous, values
		return next, hashErr, nil
	}
	valueErr = unusable(r.ValueKeyDir, next.values != nil, err)
	if next.values != nil {
		// The value key that stays can be the new hashing key.
		if _, err = releases.LoadKeys(next.current, next.previous, next.hashText, r.SigningKey); err != nil {
			return *used, unusable(r.HashKeyDir, true, err), valueErr
		}
	}
	return next, hashErr, valueErr
}

func unusable(dir string, kept bool, err error) error {
	switch {
	case err == nil:
		return nil
	case kept:
		return fmt.Errorf(string(constants.ErrReleaseKeyKept), dir, err)
	default:
		return fmt.Errorf(string(constants.ErrReleaseKeyUnusable), dir, err)
	}
}

func (w *keyWatch) look() {
	next, hashErr, valueErr := w.from.next(&w.used)
	if next.keyTexts != w.used.keyTexts {
		w.to.SetKeys(next.hash, next.values)
		if next.values != nil {
			w.lg.Info(fmt.Sprintf(string(constants.InfoReleaseKeysLoaded), releases.HashKeyID(next.hash), next.values.ID()))
		}
	}
	w.used = next
	for i, err := range []error{hashErr, valueErr} {
		reason := constants.EmptyString
		if err != nil {
			reason = err.Error()
		}
		if err != nil && reason != w.told[i] {
			w.lg.Error(reason)
		}
		w.told[i] = reason
	}
}

// run never stops looking: the exporter makes the keys after discovery started, and a Secret can be restored at any time.
func (w *keyWatch) run(ctx context.Context, every time.Duration) {
	again := time.NewTicker(every)
	defer again.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-again.C:
			w.look()
		}
	}
}

// Every replica records under a name of its own start, so a leader change loses nothing and a restart shows.
func (m *Manager) startRecorder(ctx context.Context) {
	to := m.cfg.Releases
	if to == nil {
		return
	}
	started := time.Now()
	m.recorder = recorder.New(recorder.Options{
		Producer:   to.Replica + constants.PathSeparator + started.UTC().Format(time.RFC3339Nano),
		SigningKey: to.SigningKey, ValuesOff: to.ValuesOff, Hiding: to.Hiding, Started: started,
		Apps:    func(obj *unstructured.Unstructured) []string { return m.recordedApps(ctx, obj) },
		Created: m.namespaceCreated,
	})
	keys := &keyWatch{from: to, to: m.recorder, lg: logger.GetLogger(constants.LoggerPrefixDiscoveryManager)}
	keys.look()
	go keys.run(ctx, constants.ReleaseKeysInterval)
	go m.recorder.Run(ctx, to.To)
}

// The scope names what the informers really watch, not what they were meant to: a kind the cluster lacks is not in it.
func (m *Manager) recordScope(ctx context.Context) {
	if m.recorder == nil {
		return
	}
	excluded, err := tcfghelper.ExcludedNamespaces(ctx)
	if err != nil {
		return
	}
	scope := releases.Scope{Excluded: slices.Sorted(slices.Values(excluded))}
	for _, gvr := range m.watchGVRs {
		scope.Resources = append(scope.Resources, gvr.GroupResource().String())
	}
	slices.Sort(scope.Resources)
	m.recorder.Scope(scope, time.Now())
}

func (m *Manager) namespaceCreated(ns string) time.Time {
	m.nsRunMu.Lock()
	defer m.nsRunMu.Unlock()
	return m.nsCreated[ns]
}

// The recorder can see an object before the handlers do; a grouping kept without it says nothing about it.
func (m *Manager) recordedApps(ctx context.Context, obj *unstructured.Unstructured) []string {
	m.groupsMu.Lock()
	groups, kept := m.groups[obj.GetNamespace()]
	_, grouped := groups[resourceKey(obj)]
	m.groupsMu.Unlock()
	if kept && !grouped {
		m.forgetGroups(obj.GetNamespace())
	}
	if app := m.appGroupFromCache(ctx, obj); app != constants.EmptyString {
		return []string{app}
	}
	return nil
}
