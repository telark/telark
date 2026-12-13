package images_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/images"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
	corev1 "k8s.io/api/core/v1"
)

const (
	headerETag     = "ETag"
	etagLength     = 66
	badName        = "name must be a normalized image repository of at most 255 characters"
	notFound       = "image repository not found"
	unavailable    = "image inventory unavailable, retry later"
	retryAfter     = "5"
	overLongPath   = 250
	metaUnreadable = "meta unreadable"
	sumUnreadable  = "summary unreadable"
)

type answer[T any] struct {
	Message string `json:"message"`
	Data    T      `json:"data"`
}

func serve(t *testing.T, c *images.Collector, handler http.HandlerFunc, target, ifNoneMatch string) *httptest.ResponseRecorder {
	t.Helper()
	imageshandler.InitService(c)
	t.Cleanup(func() { imageshandler.InitService(nil) })
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	r.Header.Set("If-None-Match", ifNoneMatch)
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

func body[T any](t *testing.T, w *httptest.ResponseRecorder, status int) answer[T] {
	t.Helper()
	var out answer[T]
	if w.Code != status {
		t.Fatalf("status = %d, want %d: %s", w.Code, status, w.Body)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func list(t *testing.T, c *images.Collector) answer[images.ListData] {
	t.Helper()
	return body[images.ListData](t, serve(t, c, imageshandler.ListImages, listURL, ""), http.StatusOK)
}

func repository(t *testing.T, c *images.Collector) answer[images.RepositoryData] {
	t.Helper()
	return body[images.RepositoryData](t, serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), ""), http.StatusOK)
}

func repositoryURL(name string) string {
	return listURL + "/repository?name=" + url.QueryEscape(name)
}

func inventory() []*corev1.Pod {
	return []*corev1.Pod{
		webPod(one, nginx127, one),
		deployed(nsPay, api, one, app(nginx125, two)),
		deployed(nsSystem, proxy, one, app(nginx125, two)),
		deployed(nsSystem, "coredns", one, app("coredns:1.11", three)),
		pod(nsShop, "starting", nil, ctr{name: appName, image: redis74}),
	}
}

func TestListImages(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	e.exclude(t, nsSystem)

	w := serve(t, c, imageshandler.ListImages, listURL, "")
	got := body[images.ListData](t, w, http.StatusOK)
	same(t, "message", got.Message, "images listed")
	row := e.summary(t, nginx)
	// coredns runs only in an excluded namespace, and nginx loses that namespace.
	row.Namespaces, row.RegistryURL = []string{nsPay, nsShop}, nginxPage
	same(t, "inventory", got.Data, images.ListData{
		Enabled: true, CollectedAt: e.lastPass(t), Complete: true, Unresolved: one, Repositories: []imagedata.RepositorySummary{row},
	})
	etag := w.Header().Get(headerETag)
	same(t, "ETag is a quoted sha256", []any{len(etag), strings.HasPrefix(etag, `"`)}, []any{etagLength, true})

	// nginx turns a strong tag weak when it compresses the body.
	for _, sent := range []string{etag, "W/" + etag, `"other", ` + etag} {
		again := serve(t, c, imageshandler.ListImages, listURL, sent)
		same(t, "answer to If-None-Match "+sent, []any{again.Code, again.Body.Len(), again.Header().Get(headerETag)},
			[]any{http.StatusNotModified, none, etag})
	}
	e.exclude(t)
	changed := serve(t, c, imageshandler.ListImages, listURL, etag)
	same(t, "answer once the excluded namespaces changed", []any{changed.Code, changed.Header().Get(headerETag) != etag}, []any{http.StatusOK, true})
}

// What a pass stored mixes every namespace it listed, so another excluded list hides it all until the next pass.
func TestInventoryHiddenUntilAPassUsesTheExcludedNamespaces(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	e.excluded = []string{nsSystem}
	same(t, "inventory", list(t, c).Data, images.ListData{Enabled: true, Repositories: []imagedata.RepositorySummary{}})
	got := body[any](t, serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), ""), http.StatusNotFound)
	same(t, "repository answer", []any{got.Message, got.Data}, []any{notFound, nil})

	c = e.pass(t, inventory()...)
	row := e.summary(t, nginx)
	row.RegistryURL = nginxPage
	same(t, "inventory after the next pass", list(t, c).Data, images.ListData{
		Enabled: true, CollectedAt: e.lastPass(t), Complete: true, Unresolved: one,
		Repositories: []imagedata.RepositorySummary{row},
	})
	// nginx:1.25 ran in pay and in the excluded namespace: one pod and one workload are left of it.
	same(t, "row", []any{row.Pods, row.Workloads, row.Namespaces}, []any{two, two, []string{nsPay, nsShop}})
	versions := repository(t, c).Data.Versions
	same(t, "versions", []any{len(versions), versions[one].Pods, versions[one].WorkloadsTotal}, []any{two, one, one})
}

func TestListImagesBeforeTheFirstPassAndOff(t *testing.T) {
	e := newEnv(t)
	same(t, "inventory before the first pass", list(t, e.collector()).Data,
		images.ListData{Enabled: true, Repositories: []imagedata.RepositorySummary{}})

	e.pass(t, inventory()...)
	e.interval = none
	e.excludedErr = errInjected
	same(t, "inventory with interval 0", list(t, e.collector()).Data, images.ListData{Repositories: []imagedata.RepositorySummary{}})
}

func TestListImagesSkipsUnreadableRows(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	e.mr.HSet(imagedata.SummaryKey, garbled, brokenJSON)
	e.mr.HSet(imagedata.SummaryKey, "huge", `{"repository":"`+strings.Repeat("x", imagedata.MaxValueBytes)+`","namespaces":["shop"]}`)
	e.mr.HSet(imagedata.SummaryKey, "nowhere", `{"repository":"nowhere"}`)
	rows := list(t, c).Data.Repositories
	same(t, "rows, by name", []any{len(rows), rows[none].Repository}, []any{two, corednsRepo})
}

func TestImagesFailClosed(t *testing.T) {
	cases := []struct {
		name  string
		setup func(e *env) *images.Collector
	}{
		{"not started", func(*env) *images.Collector { return nil }},
		{"excluded namespaces unreadable", func(e *env) *images.Collector {
			e.excludedErr = errInjected
			return e.collector()
		}},
		{metaUnreadable, func(e *env) *images.Collector {
			e.mr.HSet(imagedata.MetaKey, imagedata.MetaLastPassAt, "soon")
			return e.collector()
		}},
		{sumUnreadable, func(e *env) *images.Collector {
			e.rdb.AddHook(&hook{fail: on(hgetall, imagedata.SummaryKey)})
			return e.collector()
		}},
		{"valkey down", func(e *env) *images.Collector {
			e.mr.Close()
			return e.collector()
		}},
	}
	// The repository route reads neither the whole meta hash nor the whole list.
	listOnly := []string{metaUnreadable, sumUnreadable}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			e.pass(t, inventory()...)
			col := c.setup(e)
			wantUnavailable(t, serve(t, col, imageshandler.ListImages, listURL, ""))
			if !strings.Contains(strings.Join(listOnly, ""), c.name) {
				wantUnavailable(t, serve(t, col, imageshandler.GetRepository, repositoryURL(nginx), ""))
			}
		})
	}
}

func wantUnavailable(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	got := body[any](t, w, http.StatusServiceUnavailable)
	same(t, "answer", []any{got.Message, got.Data, w.Header().Get("Retry-After")}, []any{unavailable, nil, retryAfter})
}

func TestGetRepository(t *testing.T) {
	e := newEnv(t)
	e.pass(t, webPod(one, nginx127, one), deployed(nsSystem, proxy, one, app(nginx127, one)))
	c := e.pass(t,
		webPod(one, nginx127, four),
		deployed(nsSystem, proxy, one, app(nginx127, four)),
		deployed(nsPay, api, one, app(nginx125, two)),
		deployed(nsPay, "edge", one, app("nginx:v1.26.1", three)))
	e.exclude(t, nsSystem)
	// The newest event first: the visible workload's, then the excluded namespace's.
	visible := e.history(t)[none:one]
	e.mr.HSet(imagedata.RepositoryKey(nginx), garbled, brokenJSON)
	if _, err := e.mr.Lpush(imagedata.HistoryKey(nginx), brokenJSON); err != nil {
		t.Fatal(err)
	}

	got := repository(t, c)
	same(t, "answer", []any{got.Message, got.Data.Repository, got.Data.OrderKnown, got.Data.CollectedAt},
		[]any{"image repository read", nginx, true, e.lastPass(t)})
	order := make([]string, len(got.Data.Versions))
	for i, v := range got.Data.Versions {
		order[i] = v.Digest
	}
	// 1.27 twice (seen in the same hour, so the running digest first), then 1.26.1, then 1.25.
	same(t, "version order", order, []string{digest(four), digest(one), digest(three), digest(two)})
	running, replaced := got.Data.Versions[none], got.Data.Versions[one]
	same(t, "running version, with only the visible workload",
		[]any{running.Running, running.TagMoved, running.WorkloadsTotal, running.Workloads},
		[]any{true, true, two, []imagedata.WorkloadRef{{Namespace: nsShop, Kind: kindDeployment, Name: web, Container: appName}}})
	same(t, "replaced version", []any{replaced.Running, replaced.Workloads}, []any{false, []imagedata.WorkloadRef{}})
	same(t, "history, with only the visible workload's event", got.Data.History, visible)
}

func TestGetRepositoryNotModified(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	first := serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), "")
	etag := first.Header().Get(headerETag)
	same(t, "first answer, with a quoted sha256", []any{first.Code, len(etag), strings.HasPrefix(etag, `"`)}, []any{http.StatusOK, etagLength, true})
	// nginx turns a strong tag weak when it compresses the body.
	for _, sent := range []string{etag, "W/" + etag} {
		again := serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), sent)
		same(t, "answer to If-None-Match "+sent, []any{again.Code, again.Body.Len(), again.Header().Get(headerETag)},
			[]any{http.StatusNotModified, none, etag})
	}

	// The tag is of the body the reader gets: without the excluded namespace's workload it is another one.
	e.exclude(t, nsSystem)
	filtered := serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), etag)
	same(t, "answer once a namespace is excluded", []any{filtered.Code, filtered.Header().Get(headerETag) != etag}, []any{http.StatusOK, true})
	refused := serve(t, c, imageshandler.GetRepository, repositoryURL(corednsRepo), etag)
	same(t, "a 404 carries no tag", []any{refused.Code, refused.Header().Get(headerETag)}, []any{http.StatusNotFound, ""})
}

func TestGetRepositoryOrderFallsBackToLastSeen(t *testing.T) {
	cases := []struct {
		name string
		tag  string
	}{
		{"a tag that is no version", "nginx:latest"},
		{"two flavors", "nginx:1.28-alpine"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			col := e.pass(t, barePods(three, func(i int) string { return []string{nginx127, c.tag, nginx125}[i] }, next)...)
			// Seen an hour later than the others.
			v := e.version(t, nginx, digest(three))
			v.LastSeen += hourSec
			e.mr.HSet(imagedata.RepositoryKey(nginx), digest(three), mustJSON(t, v))
			got := repository(t, col).Data
			same(t, "order: the last seen first, then by digest",
				[]any{got.OrderKnown, got.Versions[none].Digest, got.Versions[one].Digest}, []any{false, digest(three), digest(one)})
		})
	}
}

func TestGetRepositoryRefusals(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	e.exclude(t, nsSystem)
	cases := []struct {
		name    string
		target  string
		status  int
		message string
	}{
		{"no name", listURL + "/repository", http.StatusBadRequest, badName},
		{"short name", repositoryURL("nginx"), http.StatusBadRequest, badName},
		{"with a tag", repositoryURL(nginx + ":" + tag127), http.StatusBadRequest, badName},
		{"with a digest", repositoryURL(nginx + "@" + digest(one)), http.StatusBadRequest, badName},
		{"with a newline", repositoryURL(nginx + "\nforged"), http.StatusBadRequest, badName},
		{"too long", repositoryURL("ghcr.io/" + strings.Repeat("a", overLongPath)), http.StatusBadRequest, badName},
		{"unknown", repositoryURL("docker.io/library/unknown"), http.StatusNotFound, notFound},
		{"only in an excluded namespace", repositoryURL(corednsRepo), http.StatusNotFound, notFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := body[any](t, serve(t, c, imageshandler.GetRepository, tc.target, ""), tc.status)
			same(t, "answer", []any{got.Message, got.Data}, []any{tc.message, nil})
		})
	}
}

func TestGetRepositoryHistoryReadFails(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	if err := e.mr.Set(imagedata.HistoryKey(nginx), "not a list"); err != nil {
		t.Fatal(err)
	}
	wantUnavailable(t, serve(t, c, imageshandler.GetRepository, repositoryURL(nginx), ""))
}
