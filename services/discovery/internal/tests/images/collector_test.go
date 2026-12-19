package images_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/api/images"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
)

const (
	nginx128     = "nginx:1.28"
	localTool    = "docker.io/local/tool"
	goneRepo     = "docker.io/library/gone"
	dbKey        = "images:wc:shop/statefulset/db"
	runInterval  = 10 * time.Millisecond
	runDeadline  = 10 * time.Second
	firstPods    = "6"
	firstCtrs    = "7"
	firstUnknown = "2"
	passLine     = "[images] pass: 6 pods, 7 containers, 2 unresolved, truncated=false, "
	writeFailed  = "[images] pass write failed: images store: injected"
	listFailed   = "[images] pass incomplete, nothing written or pruned: list running pods: continue token expired"
	skipped      = "[images] pass skipped, excluded namespaces unreadable: injected"
)

func workloadKeys(e *env) []string {
	var out []string
	for _, key := range e.mr.Keys() {
		if strings.HasPrefix(key, imagedata.WorkloadKeyPrefix) {
			out = append(out, key)
		}
	}
	return out
}

func firstPass(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	busy := app(nginx127, one)
	busy.restarts, busy.oom = two, true
	e.pass(t,
		webPod(one, nginx127, one),
		deployed(nsShop, web, two, busy),
		pod(nsShop, "db-0", controller("StatefulSet", "db"),
			ctr{name: "init", image: "local/tool:dev", id: "docker://" + digest(nine), init: true}, app("postgres:16.4", two)),
		pod(nsShop, "batch-1-x", controller("Job", "batch-1"), app(nginx127, one)),
		pod(nsShop, "starting", nil, ctr{name: appName, image: nginx127}),
		pod(nsShop, "odd", nil, ctr{name: appName, image: "Not An Image", id: digest(three)}),
	)
	return e
}

func TestFirstPassStoresTrackedWorkloads(t *testing.T) {
	e := firstPass(t)
	got := e.web(t)
	nowSec := time.Now().Unix()
	same(t, "firstSeen within the last seconds", got.FirstSeen <= nowSec && got.FirstSeen > nowSec-hourSec, true)
	same(t, "lastSeen, rounded to the hour", got.LastSeen, got.FirstSeen-got.FirstSeen%hourSec)
	same(t, "web container", got, imagedata.ContainerImage{
		Container: appName, Image: nginx127, Repository: nginx, Tag: tag127, Digest: digest(one),
		Digests: []imagedata.DigestPods{{Digest: digest(one), Pods: two}}, Pods: two, Restarts: two, OOMKills: one,
		FirstSeen: got.FirstSeen, LastSeen: got.LastSeen,
	})
	init := e.container(t, nsShop, "statefulset", "db", "i/init")
	same(t, "init container", []any{init.Local, init.Init, init.Digest}, []any{true, true, digest(nine)})
	same(t, "workload keys", workloadKeys(e), []string{webKey, dbKey})
}

func TestFirstPassStoresEveryRunningImage(t *testing.T) {
	e := firstPass(t)
	v := e.version(t, nginx, digest(one))
	same(t, "version", v, imagedata.Version{
		Digest: digest(one), Tags: []string{tag127}, FirstSeen: v.FirstSeen, LastSeen: v.LastSeen, Pods: three, Restarts: two, OOMKills: one,
		Workloads: []imagedata.WorkloadRef{
			{Namespace: nsShop, Kind: kindDeployment, Name: web, Container: appName},
			{Namespace: nsShop, Kind: "job", Name: "batch-1", Container: appName},
		},
		WorkloadsTotal: two,
	})
	same(t, "summary", e.summary(t, nginx), imagedata.RepositorySummary{
		Repository: nginx, Versions: one, Workloads: two, Pods: three, Namespaces: []string{nsShop}, Tags: []string{tag127},
		Restarts: two, OOMKills: one, LastSeen: v.LastSeen,
		Running: one, NewestTag: tag127, Lineup: []bool{true}, OldestSince: v.FirstSeen,
	})
	same(t, "the config-ID image's row is local", e.summary(t, localTool).Local, true)
}

func TestFirstPassWritesMetaAndTTLs(t *testing.T) {
	e := firstPass(t)
	same(t, metaName, e.meta(t), map[string]string{
		metaPods: firstPods, "containers": firstCtrs, "unresolved": firstUnknown, imagedata.MetaComplete: yes, metaTruncated: no,
		imagedata.MetaLastPassAt: strconv.Itoa(int(e.web(t).FirstSeen)), "durationMs": e.meta(t)["durationMs"],
		imagedata.MetaExcluded: e.meta(t)[imagedata.MetaExcluded],
	})
	for _, key := range e.mr.Keys() {
		same(t, key+" has a TTL", e.mr.TTL(key) > none, true)
	}
	same(t, "pass lines", len(e.log.infos), one)
	same(t, "pass line", strings.HasPrefix(e.log.infos[none], passLine), true)
}

func TestSpecChangeIsRecordedButNotAsMoved(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one))
	first := e.web(t)
	e.pass(t, webPod(one, nginx128, two))

	got := e.web(t)
	same(t, "change", []any{got.PrevDigest, got.Digest, got.TagMovedAt, got.FirstSeen}, []any{digest(one), digest(two), int64(none), first.FirstSeen})
	same(t, "changedAt is set", got.ChangedAt >= first.FirstSeen, true)
	same(t, "history", e.history(t), []imagedata.DigestEvent{{
		At: got.ChangedAt, Namespace: nsShop, Kind: kindDeployment, Name: web, Container: appName, Tag: "1.28", From: digest(one), To: digest(two),
	}})
	same(t, "images:moved exists", e.mr.Exists(imagedata.MovedKey), false)
	sum := e.summary(t, nginx)
	same(t, "summary", []any{sum.LastChangedAt, sum.TagMoved, sum.Versions}, []any{got.ChangedAt, false, two})
	old := e.version(t, nginx, digest(one))
	same(t, "replaced version", []any{old.Pods, old.Workloads, old.Tags}, []any{none, []imagedata.WorkloadRef{}, []string{tag127}})
	same(t, "history TTL", e.mr.TTL(imagedata.HistoryKey(nginx)), imagedata.HistoryTTL)
}

func TestTagMoved(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one))
	e.pass(t, webPod(one, nginx127, two))

	got := e.web(t)
	same(t, "moved", []any{got.TagMovedAt, got.PrevDigest}, []any{got.ChangedAt, digest(one)})
	same(t, "tagMovedAt is set", got.TagMovedAt >= got.FirstSeen, true)
	event := imagedata.DigestEvent{
		At: got.ChangedAt, Namespace: nsShop, Kind: kindDeployment, Name: web, Container: appName, Tag: tag127,
		From: digest(one), To: digest(two), TagMoved: true,
	}
	same(t, "history", e.history(t), []imagedata.DigestEvent{event})
	score, err := e.mr.ZScore(imagedata.MovedKey, imagedata.WorkloadMember(nsShop, kindDeployment, web))
	same(t, "images:moved score", []any{int64(score), err}, []any{got.TagMovedAt, nil})
	same(t, "moved flags of the new version, the old one and the row",
		[]bool{e.version(t, nginx, digest(two)).TagMoved, e.version(t, nginx, digest(one)).TagMoved, e.summary(t, nginx).TagMoved},
		[]bool{true, false, true})

	e.pass(t, webPod(one, nginx127, two))
	same(t, "history after an unchanged pass", e.history(t), []imagedata.DigestEvent{event})
	same(t, "container after an unchanged pass", e.web(t), got)
}

func TestPinnedAndLocalImagesNeverCountAsMoved(t *testing.T) {
	cases := []struct {
		name          string
		image         string
		before, after string
	}{
		{"digest-pinned", nginx127 + "@" + digest(one), registryID(nginx127, one), registryID(nginx127, two)},
		{"local before", nginx127, "docker://" + digest(one), registryID(nginx127, two)},
		{"local after", nginx127, registryID(nginx127, one), "docker://" + digest(two)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.pass(t, deployed(nsShop, web, one, ctr{name: appName, image: c.image, id: c.before}))
			e.pass(t, deployed(nsShop, web, one, ctr{name: appName, image: c.image, id: c.after}))
			got := e.web(t)
			same(t, "container", []any{got.Digest, got.TagMovedAt, got.ChangedAt}, []any{digest(two), int64(none), int64(none)})
			same(t, "history", e.history(t), []imagedata.DigestEvent{})
			same(t, "images:moved exists", e.mr.Exists(imagedata.MovedKey), false)
		})
	}
}

func TestRolloutKeepsTheMajorityDigest(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one), webPod(two, nginx127, one))
	e.pass(t, webPod(one, nginx127, one), webPod(two, nginx127, one), webPod(three, nginx127, two))
	mid := e.web(t)
	same(t, "mid-rollout container", []any{mid.Digest, mid.TagMovedAt, mid.Digests},
		[]any{digest(one), int64(none), []imagedata.DigestPods{{Digest: digest(one), Pods: two}, {Digest: digest(two), Pods: one}}})

	e.pass(t, webPod(one, nginx127, one), webPod(three, nginx127, two), webPod(four, nginx127, two))
	done := e.web(t)
	same(t, "container once the new digest holds the majority", []any{done.Digest, done.TagMovedAt}, []any{digest(two), done.ChangedAt})

	// The most common spec image decides first: one pod of a newer spec does not change the record.
	e.pass(t, webPod(three, nginx127, two), webPod(four, nginx127, two), webPod(five, nginx128, three))
	spec := e.web(t)
	same(t, "container with one pod on a newer spec", []any{spec.Image, spec.Digest, spec.Pods}, []any{nginx127, digest(two), three})
}

func TestNewerComparesOnlyOneFlavor(t *testing.T) {
	const alpine127, mixed = "1.27-alpine", "mixed"
	e := newEnv(t)
	e.pass(t,
		webPod(one, "nginx:1.25-alpine", one),
		deployed(nsShop, api, one, app("nginx:"+alpine127, two)),
		deployed(nsPay, api, one, app("nginx:v1.27-alpine", two)),
		deployed(nsPay, "edge", one, app("nginx:1.26-alpine", three)),
		deployed(nsShop, "plain", one, app("nginx:1.29", four)),
		deployed(nsShop, "old", one, app("nginx:1.20", five)),
		deployed(nsShop, "moving", one, app("nginx:latest", six)),
		deployed(nsShop, "built", one, ctr{name: appName, image: "nginx:1.1-alpine", id: "docker://" + digest(seven)}),
		deployed(nsShop, mixed, one, app("redis:7.2", eight)), deployed(nsShop, mixed, two, app(redis74, nine)),
		deployed(nsShop, mixed, three, app(redis74, nine)),
	)
	cases := []struct {
		namespace, name string
		want            *imagedata.Newer
	}{
		{nsShop, web, &imagedata.Newer{Tag: alpine127, Workloads: one}},
		{nsPay, "edge", &imagedata.Newer{Tag: alpine127, Workloads: one}},
		{nsShop, api, nil},
		{nsShop, "plain", nil},
		{nsShop, "old", &imagedata.Newer{Tag: "1.29", Workloads: one}},
		{nsShop, "moving", nil},
		{nsShop, "built", nil},
		{nsShop, mixed, nil},
	}
	for _, c := range cases {
		same(t, c.namespace+"/"+c.name+" newer", e.container(t, c.namespace, kindDeployment, c.name, appField).Newer, c.want)
	}
}

func TestUnchangedPassRewritesNoField(t *testing.T) {
	e := newEnv(t)
	pods := []*corev1.Pod{webPod(one, nginx127, one), deployed(nsShop, api, one, app(redis74, two))}
	e.pass(t, pods...)
	h := &hook{}
	e.rdb.AddHook(h)
	e.pass(t, pods...)
	same(t, "hashes an unchanged pass wrote", h.writes, none)

	busy := app(redis74, two)
	busy.restarts = one
	e.pass(t, pods[none], deployed(nsShop, api, one, busy))
	// The api container, its version and its list row; nothing of nginx.
	same(t, "hashes one changed container wrote", h.writes, three)
	same(t, "restarts", e.container(t, nsShop, kindDeployment, api, appField).Restarts, one)
}

func TestGoneWorkloadsAndContainersArePruned(t *testing.T) {
	e := newEnv(t)
	e.pass(t,
		deployed(nsShop, web, one, app(nginx127, one), ctr{name: "sidecar", image: "envoy:1.30", id: "envoy@" + digest(two)}),
		deployed(nsShop, api, one, app(redis74, three)))
	e.pass(t, webPod(one, nginx127, one))

	same(t, "workload keys", workloadKeys(e), []string{webKey})
	fields := e.hash(t, webKey)
	same(t, "web fields", []any{len(fields), fields[appField] != ""}, []any{one, true})
	sum := e.summary(t, redisRepo)
	same(t, "row of a repository no pod runs", []any{sum.Pods, sum.Workloads, sum.Namespaces}, []any{none, none, []string{nsShop}})
}

func TestRetentionDropsOldVersions(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one))
	oldSec := time.Now().Add(-retention - time.Hour).Unix()
	seed := func(repository string, v imagedata.Version) {
		e.mr.HSet(imagedata.RepositoryKey(repository), v.Digest, mustJSON(t, v))
		e.mr.HSet(imagedata.SummaryKey, repository, mustJSON(t, imagedata.RepositorySummary{Repository: repository, Namespaces: []string{"gone"}}))
	}
	seed(nginx, imagedata.Version{Digest: digest(seven), LastSeen: oldSec, Tags: []string{"1.20"}})
	seed(nginx, imagedata.Version{Digest: digest(eight), LastSeen: time.Now().Unix()})
	seed(goneRepo, imagedata.Version{Digest: digest(seven), LastSeen: oldSec})
	e.mr.HSet(imagedata.RepositoryKey(nginx), garbled, brokenJSON)
	e.mr.HSet(imagedata.RepositoryKey(nginx), "huge", `"`+strings.Repeat("x", imagedata.MaxValueBytes)+`"`)
	e.pass(t, webPod(one, nginx127, one))

	versions := e.hash(t, imagedata.RepositoryKey(nginx))
	same(t, "versions kept", []any{len(versions), versions[digest(one)] != "", versions[digest(eight)] != ""}, []any{two, true, true})
	kept := e.version(t, nginx, digest(eight))
	same(t, "lists of a version no pod runs", []any{kept.Tags, kept.Workloads}, []any{[]string{}, []imagedata.WorkloadRef{}})
	same(t, "a repository with no version left",
		[]any{e.mr.Exists(imagedata.RepositoryKey(goneRepo)), e.hash(t, imagedata.SummaryKey)[goneRepo]}, []any{false, ""})
}

func TestExcludedNamespacesAreSkipped(t *testing.T) {
	e := newEnv(t)
	e.excluded = []string{nsSystem}
	e.pass(t, webPod(one, nginx127, one), deployed(nsSystem, "coredns", one, app("coredns:1.11", two)))
	same(t, "the excluded workload's key exists", e.mr.Exists(imagedata.WorkloadKey(nsSystem, kindDeployment, "coredns")), false)
	same(t, "the excluded image's row", e.hash(t, imagedata.SummaryKey)[corednsRepo], "")
	same(t, "meta pods", e.meta(t)[metaPods], yes)
}

// A stored version, its tags and its first sighting may come from a namespace that is excluded now.
// Inside a bubble the clock stands still between passes, so FirstSeen never crosses a second.
func TestNewlyExcludedNamespaceLeavesNothingBehind(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		e := newEnv(t)
		e.pass(t, webPod(one, nginx127, one), deployed(nsSystem, proxy, one, app(nginx125, two)), deployed(nsSystem, proxy, two, app(nginx127, one)))
		e.mr.HSet(imagedata.RepositoryKey(nginx), digest(one),
			mustJSON(t, imagedata.Version{Digest: digest(one), FirstSeen: one, Tags: []string{"old"}}))
		e.mr.HSet(imagedata.SummaryKey, nginx, mustJSON(t, imagedata.RepositorySummary{Repository: nginx, LastChangedAt: one}))
		e.excluded = []string{nsSystem}
		e.pass(t, webPod(one, nginx127, one))

		versions := e.hash(t, imagedata.RepositoryKey(nginx))
		same(t, "versions: the one only the excluded namespace ran is gone", []any{len(versions), versions[digest(two)]}, []any{one, ""})
		v := e.version(t, nginx, digest(one))
		same(t, "version rebuilt from this pass", []any{v.Pods, v.Tags, v.FirstSeen}, []any{one, []string{tag127}, e.web(t).FirstSeen})
		sum := e.summary(t, nginx)
		same(t, "row rebuilt from this pass", []any{sum.Versions, sum.Pods, sum.Tags, sum.Namespaces, sum.LastChangedAt},
			[]any{one, one, []string{tag127}, []string{nsShop}, int64(none)})

		// The same list again keeps what is stored, as any other pass does.
		mark := e.meta(t)[imagedata.MetaExcluded]
		e.pass(t)
		same(t, "the version of a workload that is gone", e.version(t, nginx, digest(one)).Pods, none)
		same(t, "mark", e.meta(t)[imagedata.MetaExcluded], mark)
	})
}

func TestPassSkippedWithoutExcludedNamespaces(t *testing.T) {
	e := newEnv(t)
	e.excludedErr = errInjected
	e.pass(t, webPod(one, nginx127, one))
	same(t, "keys", len(e.mr.Keys()), none)
	same(t, "warning", e.log.lastWarn(), skipped)
}

func TestFailedListWritesAndPrunesNothing(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one), deployed(nsShop, api, one, app(redis74, two)))
	before := e.mr.Dump()
	lastPass := e.meta(t)[imagedata.MetaLastPassAt]

	e.listErr = apierrors.NewResourceExpired("continue token expired")
	e.pass(t)
	meta := e.meta(t)
	same(t, metaName, []string{meta[imagedata.MetaComplete], meta[imagedata.MetaLastPassAt]}, []string{no, lastPass})
	e.mr.HSet(imagedata.MetaKey, imagedata.MetaComplete, yes)
	same(t, "the inventory after a failed pass", e.mr.Dump(), before)
	same(t, "warning", e.log.lastWarn(), listFailed)
}

func TestStoreFailureLeavesThePassIncomplete(t *testing.T) {
	const expire = "expire"
	cases := []struct {
		name string
		fail func(goredis.Cmder) bool
	}{
		{"mark read", on("hget", imagedata.MetaKey)},
		{"workload read", on(hgetall, imagedata.WorkloadKeyPrefix)},
		{"summary read", on(hgetall, imagedata.SummaryKey)},
		{"repository read", on(hgetall, imagedata.RepositoryKeyPrefix)},
		{"write", on(expire, imagedata.RepositoryKeyPrefix)},
		{"prune scan", on("scan", "")},
		{"prune delete", on("del", imagedata.WorkloadKeyPrefix)},
		{"meta", on(expire, imagedata.MetaKey)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.pass(t, webPod(one, nginx127, one), deployed(nsShop, api, one, app(redis74, two)))
			lastPass := e.meta(t)[imagedata.MetaLastPassAt]
			e.rdb.AddHook(&hook{fail: c.fail})
			e.pass(t, webPod(one, nginx127, one))
			same(t, "warning", e.log.lastWarn(), writeFailed)
			meta := e.meta(t)
			same(t, metaName, []string{meta[imagedata.MetaComplete], meta[imagedata.MetaLastPassAt]}, []string{no, lastPass})
		})
	}
}

func TestRunPassesAtOnceThenEveryInterval(t *testing.T) {
	e := newEnv(t)
	e.interval = runInterval
	c := e.collector(webPod(one, nginx127, one))
	ctx, cancel := context.WithCancel(t.Context())
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		c.Run(ctx)
	}()
	deadline := time.Now().Add(runDeadline)
	for e.log.passes() < two && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	testutil.Within(t, "the collector to stop with its context", stopped)
	same(t, "a pass at the start and one more after the interval", e.log.passes() >= two, true)
	same(t, "pods", e.summary(t, nginx).Pods, one)
}

func TestVersionKeepsTheTagsItWasSeenWith(t *testing.T) {
	const stable = "nginx:stable"
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one))
	e.pass(t, webPod(one, stable, one))
	e.pass(t, webPod(one, stable, one))
	same(t, "tags, the current one first", e.version(t, nginx, digest(one)).Tags, []string{"stable", tag127})
}
