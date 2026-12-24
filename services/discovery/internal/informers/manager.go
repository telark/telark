package informers

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/telark/telark/internal/api/logger"
	applicationmodel "github.com/telark/telark/internal/api/resources/application"
	kcoreinformers "github.com/telark/telark/internal/kcore/informers"
	"github.com/telark/telark/internal/kcore/k8sclient"
	"github.com/telark/telark/internal/releases/recorder"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/config"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/core/applications/history/manifestdiff"
	historyshared "github.com/telark/telark/services/discovery/internal/core/applications/history/shared"
	tcfghelper "github.com/telark/telark/services/discovery/internal/helpers/telarkconfig"
	"golang.org/x/time/rate"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/dynamicinformer"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/cache"
)

//nolint:containedctx // lifecycle root for flush and event handlers
type Manager struct {
	cfg                 Config
	rootCtxMu           sync.RWMutex
	rootCtx             context.Context
	informersMu         sync.RWMutex
	informers           map[string]cache.SharedIndexInformer
	nsRunMu             sync.Mutex
	nsCancels           map[string]context.CancelFunc
	nsCreated           map[string]time.Time
	recorder            *recorder.Recorder
	watchGVRs           []schema.GroupVersionResource
	coalesce            *coalescer
	getStoredApp        func(string) (*applicationmodel.Application, error)
	getSnapshotManifest snapshotManifestFn
	flushLimiter        *rate.Limiter
	kubeClient          *kubernetes.Clientset
	appNamesMu          sync.RWMutex
	appNames            map[string]struct{}
	nsPrewarmMu         sync.Mutex
	nsPrewarms          map[string]*nsPrewarm
	nsPrewarmGen        uint64
	reconcileMu         sync.Mutex
	groupsMu            sync.Mutex
	groups              map[string]map[string]string // per namespace, resource key → app, dropped by any change there
	groupsGen           uint64
}

func newManager(cfg Config) *Manager {
	flushRate := config.InformerFlushRatePerSec()
	m := &Manager{
		cfg:                 cfg,
		informers:           make(map[string]cache.SharedIndexInformer),
		nsCancels:           make(map[string]context.CancelFunc),
		nsPrewarms:          make(map[string]*nsPrewarm),
		getStoredApp:        clients.NewExporterClient().GetApplicationByNameFresh,
		getSnapshotManifest: clients.NewSnapshotClient().GetSnapshotManifest,
		flushLimiter:        rate.NewLimiter(rate.Limit(flushRate), flushRate),
	}
	kc, _ := k8sclient.InitKubernetesClient()
	m.kubeClient = kc
	m.coalesce = newCoalescer(
		constants.CoalesceWindowSec*time.Second,
		constants.CoalesceMaxWaitSec*time.Second,
		constants.CoalesceBufferMaxEntries,
		cfg.RDB,
		func() context.Context { return m.ctxOrBackground() },
		cfg.LeaderFn,
		func(app string, buf map[string]*unstructured.Unstructured) error {
			return m.flushApp(app, buf)
		},
	)
	return m
}

func (m *Manager) run(ctx context.Context) {
	m.rootCtxMu.Lock()
	m.rootCtx = ctx
	m.rootCtxMu.Unlock()
	lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	lg.Info(string(constants.InfoInformersFactoryStart))
	dyn, err := k8sclient.InitDynamicClient()
	if err != nil {
		lg.Warn(fmt.Sprintf(string(constants.WarnInformersInitFailed), err))
		return
	}
	resync := kcoreinformers.JitteredResync(constants.InformerResyncSec*time.Second, constants.InformerResyncJitterFraction)
	if m.cfg.DiscoverApps == nil {
		return
	}
	m.refreshKnownApps(ctx)
	watchKinds := watchKindSet()
	gvrs, ok := m.resolveWatchGVRs(ctx, watchKinds)
	if !ok {
		return
	}
	m.watchGVRs = gvrs
	m.startRecorder(ctx)
	go m.watchLeaderResume(ctx)
	nsTick := time.NewTicker(time.Duration(constants.TelarkConfigExcludedPollSec) * time.Second)
	defer nsTick.Stop()
	appsTick := time.NewTicker(constants.InformerKnownAppsRefresh)
	defer appsTick.Stop()
	m.reconcileNamespaceWatchers(ctx, dyn, resync)
	for {
		select {
		case <-ctx.Done():
			m.coalesce.stopAllTimers()
			m.stopAllNamespaceWatchers()
			return
		case <-nsTick.C:
			m.reconcileNamespaceWatchers(ctx, dyn, resync)
		case <-appsTick.C:
			m.refreshKnownApps(ctx)
		}
	}
}

// A failed refresh keeps the previous set; nil (no apps yet) treats every app as known.
func (m *Manager) refreshKnownApps(ctx context.Context) {
	apps, err := m.cfg.DiscoverApps(ctx, m.cfg.RDB)
	if err != nil {
		logger.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(
			fmt.Sprintf(string(constants.WarnInformersDiscoverAppsFailed), err),
		)
		return
	}
	m.appNamesMu.Lock()
	m.appNames = knownAppNames(apps)
	m.appNamesMu.Unlock()
	m.reconcileInBackground(ctx, apps)
}

// One pass at a time, off the run loop: a drift-heavy pass waits on the
// exporter per app and must neither hold the tick nor pile up behind it.
func (m *Manager) reconcileInBackground(ctx context.Context, apps []applicationmodel.Application) {
	if !m.isLeader(ctx) || !m.informersSynced() || !m.reconcileMu.TryLock() {
		return
	}
	go func() {
		defer m.reconcileMu.Unlock()
		m.reconcileRecorded(ctx, apps)
	}()
}

func (m *Manager) attachInformer(
	factory dynamicinformer.DynamicSharedInformerFactory,
	ns string,
	gvr schema.GroupVersionResource,
) cache.SharedIndexInformer {
	inf := factory.ForResource(gvr).Informer()
	_ = inf.AddIndexers(appIndexers())
	_ = inf.SetWatchErrorHandler(func(_ *cache.Reflector, err error) {
		logger.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(
			fmt.Sprintf(string(constants.WarnInformerWatchError), ns, gvr.Resource, err),
		)
	})
	key := informerIndexKey(ns, gvr)
	m.informersMu.Lock()
	m.informers[key] = inf
	m.informersMu.Unlock()
	_, _ = inf.AddEventHandler(cache.ResourceEventHandlerFuncs{
		AddFunc: func(obj any) {
			m.forgetGroupsOf(obj)
			if !inf.HasSynced() {
				return
			}
			timedHandler(ns, gvr.Resource, constants.InformerEventAdd, func() { m.onAdd(obj) })
		},
		UpdateFunc: func(oldObj, newObj any) {
			if groupingMoved(oldObj, newObj) {
				m.forgetGroupsOf(newObj)
			}
			if !inf.HasSynced() {
				return
			}
			timedHandler(ns, gvr.Resource, constants.InformerEventUpdate, func() { m.onUpdate(oldObj, newObj) })
		},
		DeleteFunc: func(obj any) {
			m.forgetGroupsOf(obj)
			if !inf.HasSynced() {
				return
			}
			timedHandler(ns, gvr.Resource, constants.InformerEventDelete, func() { m.onDelete(obj) })
		},
	})
	return inf
}

func (m *Manager) watchLeaderResume(ctx context.Context) {
	wasLeader := false
	ticker := time.NewTicker(constants.DiscoveryLeaderGatePoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			now := m.isLeader(ctx)
			if now && !wasLeader {
				m.coalesce.resumeFromRedis(ctx)
				// A failover lands on synced informers: catch up now rather than
				// at the next tick. At startup the tick runs it once synced.
				if m.informersSynced() {
					m.refreshKnownApps(ctx)
				}
			} else if !now && wasLeader {
				m.coalesce.stopAllTimers()
			}
			wasLeader = now
		}
	}
}

func (m *Manager) onAdd(obj any) {
	u, ok := obj.(*unstructured.Unstructured)
	if !ok || u == nil {
		return
	}
	ctx := m.ctxOrBackground()
	// A fresh ADD has no pre-image; the flush diffs it against the stored resource list.
	// A replayed one (startup, resync) is already there. Local filters run before the Valkey leader check.
	if informerExcludedKind(u.GetKind()) || eventLag(u) > constants.InformerAddFreshWindow || namespaceExcluded(ctx, u.GetNamespace()) {
		return
	}
	if !m.isLeader(ctx) {
		return
	}
	app := m.appGroupFromCache(ctx, u)
	if app == constants.EmptyString {
		return
	}
	// A new app's first snapshot is taken from live state when its namespace is
	// prewarmed: do it now, not at the next prewarm tick, so changes after it are recorded.
	if !m.isKnownAppName(app) {
		m.runPrewarmNS(u.GetNamespace(), app)
		return
	}
	m.coalesce.schedule(app, resourceKey(u), nil)
}

func (m *Manager) onUpdate(oldObj, newObj any) {
	oldU, ok := oldObj.(*unstructured.Unstructured)
	newU, ok2 := newObj.(*unstructured.Unstructured)
	if !ok || !ok2 || oldU == nil || newU == nil {
		return
	}
	ctx := m.ctxOrBackground()
	// Local filters first: most updates are status writes, and the leader check is a Valkey round trip.
	if informerExcludedKind(newU.GetKind()) || isResyncArtifact(oldU, newU) || namespaceExcluded(ctx, newU.GetNamespace()) {
		return
	}
	if !m.isLeader(ctx) {
		return
	}
	app := m.appGroupFromCache(ctx, newU)
	if app == constants.EmptyString {
		return
	}
	if !m.isKnownAppName(app) {
		return
	}
	key := resourceKey(newU)
	lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	rep, repFound, _ := unstructured.NestedInt64(oldU.Object, constants.K8sObjectFieldSpec, constants.K8sObjectFieldReplicas)
	var repv any = constants.DashSeparator
	if repFound {
		repv = rep
	}
	lg.Info(fmt.Sprintf(
		string(constants.InfoInformerOldObjectCaptured),
		app, oldU.GetKind(), oldU.GetNamespace(), oldU.GetName(), repv, eventLag(newU),
	))
	m.coalesce.schedule(app, key, oldU)
}

func knownAppNames(apps []applicationmodel.Application) map[string]struct{} {
	if len(apps) == constants.DefaultInitValue {
		return nil
	}
	set := make(map[string]struct{}, len(apps))
	for i := range apps {
		if apps[i].Name != constants.EmptyString {
			set[apps[i].Name] = struct{}{}
		}
	}
	return set
}

func (m *Manager) isKnownAppName(app string) bool {
	if app == constants.EmptyString {
		return false
	}
	m.appNamesMu.RLock()
	defer m.appNamesMu.RUnlock()
	if m.appNames == nil {
		return true
	}
	_, ok := m.appNames[app]
	return ok
}

// A controller status write leaves the diff roots untouched; the flush it
// would open publishes nothing unless the counters ComputeHealth reads or the
// owner references grouping follows moved with it.
func isResyncArtifact(oldU, newU *unstructured.Unstructured) bool {
	if oldU == nil || newU == nil {
		return false
	}
	if !reflect.DeepEqual(manifestdiff.RootValues(oldU), manifestdiff.RootValues(newU)) {
		return false
	}
	return cmp.Equal(observedState(oldU), observedState(newU))
}

func observedState(u *unstructured.Unstructured) []any {
	out := make([]any, constants.DefaultInitValue, len(constants.InformerHealthStatusFields)+constants.DefaultAddValue)
	for _, field := range constants.InformerHealthStatusFields {
		v, _, _ := unstructured.NestedFieldNoCopy(u.Object, historyshared.ManifestStatusKey, field)
		out = append(out, v)
	}
	return append(out, u.GetOwnerReferences())
}

func (m *Manager) onDelete(obj any) {
	if tomb, isTomb := obj.(cache.DeletedFinalStateUnknown); isTomb {
		obj = tomb.Obj
	}
	u, ok := obj.(*unstructured.Unstructured)
	if !ok || u == nil {
		return
	}
	ctx := m.ctxOrBackground()
	ns := u.GetNamespace()
	if informerExcludedKind(u.GetKind()) || namespaceExcluded(ctx, ns) {
		return
	}
	if !m.isLeader(ctx) {
		return
	}
	app := m.appGroupFromCache(ctx, u)
	if !m.isKnownAppName(app) {
		m.runPrewarmNS(ns, constants.EmptyString)
		return
	}
	// The deleted object is the pre-image: the flush records the removal and
	// the snapshot keeps a copy of it.
	m.coalesce.schedule(app, resourceKey(u), u)
}

func (m *Manager) runPrewarmNS(ns, app string) {
	if m.cfg.RunPrewarmNS == nil {
		return
	}
	m.nsPrewarmMu.Lock()
	defer m.nsPrewarmMu.Unlock()
	p, ok := m.nsPrewarms[ns]
	if !ok {
		p = &nsPrewarm{since: time.Now(), apps: make(map[string]struct{})}
		m.nsPrewarms[ns] = p
	}
	if app != constants.EmptyString {
		p.apps[app] = struct{}{}
	}
	if !p.running {
		m.armPrewarm(ns, p)
		return
	}
	// One prewarm at a time per namespace: events during it queue a single rerun.
	if !p.rerun {
		p.rerun, p.since = true, time.Now()
	}
}

func (m *Manager) armPrewarm(ns string, p *nsPrewarm) {
	if p.timer != nil {
		p.timer.Stop()
	}
	m.nsPrewarmGen++
	p.gen = m.nsPrewarmGen
	gen := p.gen
	// Capped so churn faster than the debounce cannot postpone the prewarm forever.
	wait := min(constants.InformerPrewarmDebounce, constants.InformerPrewarmMaxWait-time.Since(p.since))
	p.timer = time.AfterFunc(wait, func() { m.firePrewarm(ns, gen) })
}

func (m *Manager) firePrewarm(ns string, gen uint64) {
	m.nsPrewarmMu.Lock()
	p, ok := m.nsPrewarms[ns]
	// A timer whose Stop came too late finds a newer generation and leaves it be.
	if !ok || p.gen != gen || p.running {
		m.nsPrewarmMu.Unlock()
		return
	}
	p.running, p.timer = true, nil
	apps := p.apps
	p.apps = make(map[string]struct{})
	m.nsPrewarmMu.Unlock()

	// The prewarm stored the app: its next adds are tracked without waiting for the known-apps refresh.
	if err := m.cfg.RunPrewarmNS(m.ctxOrBackground(), m.cfg.RDB, ns); err == nil {
		m.addKnownAppNames(apps)
	}

	m.nsPrewarmMu.Lock()
	defer m.nsPrewarmMu.Unlock()
	p.running = false
	if !p.rerun {
		delete(m.nsPrewarms, ns)
		return
	}
	p.rerun = false
	m.armPrewarm(ns, p)
}

func (m *Manager) addKnownAppNames(apps map[string]struct{}) {
	m.appNamesMu.Lock()
	defer m.appNamesMu.Unlock()
	// A nil set already counts every app as known.
	if m.appNames == nil {
		return
	}
	for app := range apps {
		m.appNames[app] = struct{}{}
	}
}

func (m *Manager) ctxOrBackground() context.Context {
	m.rootCtxMu.RLock()
	ctx := m.rootCtx
	m.rootCtxMu.RUnlock()
	if ctx != nil {
		return ctx
	}
	return context.Background()
}

func (m *Manager) isLeader(ctx context.Context) bool {
	if m.cfg.LeaderFn == nil {
		return true
	}
	return m.cfg.LeaderFn(ctx)
}

func (m *Manager) informersSynced() bool {
	m.informersMu.RLock()
	defer m.informersMu.RUnlock()
	if len(m.informers) == constants.DefaultInitValue {
		return false
	}
	for _, inf := range m.informers {
		if !inf.HasSynced() {
			return false
		}
	}
	return true
}

func namespaceExcluded(ctx context.Context, ns string) bool {
	if ns == constants.EmptyString {
		return true
	}
	return slices.Contains(tcfghelper.FetchExcludedNamespaces(ctx), ns)
}

// eventLag measures how long the API server change waited before this handler
// saw it, using the newest managedFields timestamp on the object.
func eventLag(u *unstructured.Unstructured) time.Duration {
	var newest time.Time
	for _, mf := range u.GetManagedFields() {
		if mf.Time != nil && mf.Time.After(newest) {
			newest = mf.Time.Time
		}
	}
	if newest.IsZero() {
		return time.Duration(constants.DefaultInitValue)
	}
	return time.Since(newest).Round(time.Second)
}

func timedHandler(ns, resource, event string, fn func()) {
	start := time.Now()
	fn()
	if took := time.Since(start); took > constants.InformerSlowHandlerThreshold {
		logger.GetLogger(constants.LoggerPrefixDiscoveryManager).Warn(fmt.Sprintf(
			string(constants.WarnInformerSlowHandler), ns, resource, event, took.Round(time.Millisecond),
		))
	}
}

// resolveWatchGVRs keeps retrying API discovery until it succeeds or the
// context ends: giving up would leave the informers off until a restart.
func (m *Manager) resolveWatchGVRs(ctx context.Context, watchKinds map[string]struct{}) ([]schema.GroupVersionResource, bool) {
	lg := logger.GetLogger(constants.LoggerPrefixDiscoveryManager)
	for {
		gvrs, err := kcoreinformers.GVRsForKinds(watchKinds, m.kubeClient.Discovery())
		if err == nil {
			return gvrs, true
		}
		lg.Warn(fmt.Sprintf(string(constants.WarnInformersGVRFailed), err))
		select {
		case <-ctx.Done():
			return nil, false
		case <-time.After(constants.InformersGVRRetryInterval):
		}
	}
}
