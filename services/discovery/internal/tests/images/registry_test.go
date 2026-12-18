package images_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/services/discovery/internal/core/images"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
	corev1 "k8s.io/api/core/v1"
)

const (
	toolRepo     = "ghcr.io/acme/tool"
	toolImage    = toolRepo + ":1"
	localRepo    = "quay.io/acme/local"
	registryURL  = listURL + "/registry"
	workURL      = registryURL + "/work"
	resultsURL   = registryURL + "/results"
	pullsURL     = registryURL + "/pulls"
	secretNS     = "team-a"
	secretName   = "regcred"
	noImage      = "result 0 names no repository and sha256 digest"
	unissued     = "result 0 answers no version of the last work list"
	statePending = "pending"
	badDigest    = "sha256:zz"
	readerSA     = "telark-registry-reader-sa"
	sourceURL    = "https://github.com/acme/tool"
	longText     = 600
)

func secretRef() *telarkconfig.SecretRef {
	return &telarkconfig.SecretRef{Namespace: secretNS, Name: secretName}
}

// registryPods runs nginx from Docker Hub, a tool from ghcr.io and an image built on the node.
func registryPods() []*corev1.Pod {
	return []*corev1.Pod{
		webPod(one, nginx127, one),
		deployed(nsPay, api, one, app(toolImage, four)),
		deployed(nsPay, "built", one, ctr{name: appName, image: localRepo + ":1", id: "docker://" + digest(five)}),
	}
}

func image(repo string, n int) imagedata.RegistryImage {
	return imagedata.RegistryImage{Repository: repo, Digest: digest(n)}
}

func result(repo string, n int, state string) imagedata.RegistryResult {
	return imagedata.RegistryResult{RegistryImage: image(repo, n), Meta: imagedata.RegistryMeta{State: state}}
}

func report(access string, results ...imagedata.RegistryResult) *imagedata.RegistryReport {
	return &imagedata.RegistryReport{
		Access: imagedata.RegistryAccess{State: access, Namespace: secretNS, Name: secretName}, Results: results,
	}
}

func workOf(t *testing.T, c *images.Collector) *imagedata.RegistryWork {
	t.Helper()
	w, err := c.RegistryWork(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func store(t *testing.T, c *images.Collector, r *imagedata.RegistryReport) {
	t.Helper()
	if err := c.StoreRegistryReport(t.Context(), r); err != nil {
		t.Fatal(err)
	}
}

func (e *env) registryMeta(t *testing.T, repo string, n int) (imagedata.RegistryMeta, bool) {
	t.Helper()
	if _, found := e.hash(t, imagedata.RegistryKey)[imagedata.RegistryField(repo, digest(n))]; !found {
		return imagedata.RegistryMeta{}, false
	}
	return record[imagedata.RegistryMeta](t, e, imagedata.RegistryKey, imagedata.RegistryField(repo, digest(n))), true
}

func TestRegistryWorkListsOneRunningVersionPerRegistry(t *testing.T) {
	e := newEnv(t)
	e.secret = secretRef()
	c := e.pass(t, registryPods()...)
	same(t, "work", workOf(t, c), &imagedata.RegistryWork{
		Secret: secretRef(), Images: []imagedata.RegistryImage{image(nginx, one), image(toolRepo, four)},
	})
	store(t, c, report(imagedata.AccessGranted, result(nginx, one, imagedata.RegistryOK), result(toolRepo, four, imagedata.RegistryUnreachable)))
	same(t, "work after a read and a fresh failure", workOf(t, c).Images, []imagedata.RegistryImage{})
	same(t, "issued after an empty list", issuedOf(t, c), []string{})

	old := imagedata.RegistryMeta{State: imagedata.RegistryUnreachable, CheckedAt: time.Now().Add(-2 * time.Hour).Unix()}
	e.rdb.HSet(t.Context(), imagedata.RegistryKey, imagedata.RegistryField(toolRepo, digest(four)), mustJSON(t, old),
		imagedata.RegistryField("gone.io/x", digest(nine)), mustJSON(t, old))
	same(t, "work after the retry wait", workOf(t, c).Images, []imagedata.RegistryImage{image(toolRepo, four)})
	if _, kept := e.hash(t, imagedata.RegistryKey)[imagedata.RegistryField("gone.io/x", digest(nine))]; kept {
		t.Fatal("the metadata of a version the inventory dropped was kept")
	}

	// The tool stopped running: its version stays in the inventory, but nothing reads it anymore.
	stopped := e.pass(t, webPod(one, nginx127, one))
	same(t, "work for a version that stopped", workOf(t, stopped).Images, []imagedata.RegistryImage{})
}

func issuedOf(t *testing.T, c *images.Collector) []string {
	t.Helper()
	issued, err := c.IssuedRegistryWork(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return issued
}

func TestRegistryWorkIssuesOnlyItsOwnList(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, registryPods()...)
	same(t, "issued before any work list", issuedOf(t, c), []string(nil))
	workOf(t, c)
	same(t, "issued", issuedOf(t, c), []string{imagedata.RegistryField(nginx, digest(one)), imagedata.RegistryField(toolRepo, digest(four))})
	if ttl := e.mr.TTL(imagedata.RegistryIssuedKey); ttl != imagedata.RegistryIssuedTTL {
		t.Fatalf("issued list TTL = %v, want %v", ttl, imagedata.RegistryIssuedTTL)
	}
	e.mr.FastForward(imagedata.RegistryIssuedTTL)
	same(t, "issued once the list expired", issuedOf(t, c), []string(nil))
	e.rdb.AddHook(&hook{fail: on("get", imagedata.RegistryIssuedKey)})
	if _, err := c.IssuedRegistryWork(t.Context()); err == nil {
		t.Fatal("IssuedRegistryWork answered without Valkey")
	}
}

func TestRegistryWorkIsCappedAtABatch(t *testing.T) {
	e := newEnv(t)
	c := e.collector()
	for i := range imagedata.MaxRegistryBatch + two {
		repo := fmt.Sprintf("r%02d.example.com/a", i)
		e.rdb.HSet(t.Context(), imagedata.SummaryKey, repo, "{}")
		e.rdb.HSet(t.Context(), imagedata.RepositoryKey(repo), digest(one), `{"pods":1}`)
	}
	if got := len(workOf(t, c).Images); got != imagedata.MaxRegistryBatch {
		t.Fatalf("work = %d images, want %d", got, imagedata.MaxRegistryBatch)
	}
}

func TestRegistryWorkFailsClosed(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env)
	}{
		{"the reference is unreadable", func(e *env) { e.secretErr = errInjected }},
		{"the list is unreadable", func(e *env) { e.rdb.AddHook(&hook{fail: on("hkeys", imagedata.SummaryKey)}) }},
		{"a repository is unreadable", func(e *env) { e.rdb.AddHook(&hook{fail: on(hgetall, imagedata.RepositoryKeyPrefix)}) }},
		{"the list can't be kept", func(e *env) { e.rdb.AddHook(&hook{fail: on("set", imagedata.RegistryIssuedKey)}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			c := e.pass(t, registryPods()...)
			tt.setup(e)
			if _, err := c.RegistryWork(t.Context()); err == nil {
				t.Fatal("RegistryWork answered without its inputs")
			}
			wantUnavailable(t, serve(t, c, imageshandler.GetRegistryWork, workURL, ""))
		})
	}
}

func TestCheckRegistryReport(t *testing.T) {
	tooMany := report(imagedata.AccessUnset)
	tooMany.Results = make([]imagedata.RegistryResult, imagedata.MaxRegistryBatch+one)
	issued := []string{imagedata.RegistryField(nginx, digest(one))}
	tests := []struct {
		name   string
		report *imagedata.RegistryReport
		want   string
	}{
		{"ok", report(imagedata.AccessGranted, result(nginx, one, imagedata.RegistryOK)), ""},
		{"a version the work list did not name", report(imagedata.AccessGranted, result(nginx, two, imagedata.RegistryOK)), unissued},
		{"too many results", tooMany, "more than 50 results"},
		{"an unknown access state", report("open"), "unknown access state"},
		{"no repository", report(imagedata.AccessUnset, result("Nginx", one, imagedata.RegistryOK)), noImage},
		{"no digest", report(imagedata.AccessUnset,
			imagedata.RegistryResult{RegistryImage: imagedata.RegistryImage{Repository: nginx, Digest: badDigest}}), noImage},
		{"an unknown state", report(imagedata.AccessUnset, result(nginx, one, "fine")), "result 0 has an unknown state"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if err := images.CheckRegistryReport(tt.report, issued); err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Fatalf("err = %q, want %q", got, tt.want)
			}
		})
	}
	if err := images.CheckRegistryReport(report(imagedata.AccessGranted, result(nginx, one, imagedata.RegistryOK)), nil); err == nil {
		t.Fatal("a result was accepted without a work list")
	}
}

func TestStoreRegistryReportKeepsOnlyWhatAPageCanShow(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, registryPods()...)
	dirty := imagedata.RegistryMeta{
		State: imagedata.RegistryOK, CheckedAt: farFuture, Created: -one, SizeBytes: -one,
		OS: strings.Repeat("o", longText), Arch: "amd64", Source: "javascript:alert(1)", Revision: "abc\n" + strings.Repeat("r", longText),
		Authors: "Ops <test@example.com>\n" + strings.Repeat("a", longText),
	}
	beforeSec := time.Now().Unix()
	store(t, c, report(imagedata.AccessUnset,
		imagedata.RegistryResult{RegistryImage: image(nginx, one), Meta: dirty},
		imagedata.RegistryResult{RegistryImage: image(toolRepo, four),
			Meta: imagedata.RegistryMeta{State: imagedata.RegistryAuth, Source: sourceURL}},
		result("unknown.io/x", one, imagedata.RegistryOK)))
	got, _ := e.registryMeta(t, nginx, one)
	if got.CheckedAt < beforeSec || got.CheckedAt == farFuture {
		t.Fatalf("checkedAt = %d, want discovery's own clock", got.CheckedAt)
	}
	got.CheckedAt = none
	same(t, "cleaned metadata", got, imagedata.RegistryMeta{
		State: imagedata.RegistryOK, OS: strings.Repeat("o", imagedata.MaxRegistryPlatform), Arch: "amd64",
		Revision: "abc" + strings.Repeat("r", imagedata.MaxRegistryText-three),
		Authors:  ("Ops <test@example.com>" + strings.Repeat("a", longText))[:imagedata.MaxRegistryText],
	})
	failed, _ := e.registryMeta(t, toolRepo, four)
	failed.CheckedAt = none
	same(t, "a failure keeps its state alone", failed, imagedata.RegistryMeta{State: imagedata.RegistryAuth})
	if _, kept := e.registryMeta(t, "unknown.io/x", one); kept {
		t.Fatal("a result for a version the inventory lacks was stored")
	}
}

func TestStoreRegistryReportRetriesAuthenticationWhenTheAccessChanges(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, registryPods()...)
	store(t, c, report(imagedata.AccessNotGranted, result(toolRepo, four, imagedata.RegistryAuth), result(nginx, one, imagedata.RegistryOK)))
	store(t, c, report(imagedata.AccessNotGranted))
	if _, kept := e.registryMeta(t, toolRepo, four); !kept {
		t.Fatal("the failure was dropped though the access did not change")
	}
	logged := len(e.log.infos)
	store(t, c, report(imagedata.AccessGranted))
	if _, kept := e.registryMeta(t, toolRepo, four); kept {
		t.Fatal("the authentication failure outlived the access change")
	}
	if _, kept := e.registryMeta(t, nginx, one); !kept {
		t.Fatal("a read version was dropped with the failures")
	}
	want := `[registry] secret "team-a"/"regcred": access granted`
	if got := e.log.infos; len(got) != logged+one || got[logged] != want {
		t.Fatalf("infos = %q, want one more: %s", got, want)
	}
	same(t, "work after the grant", workOf(t, c).Images, []imagedata.RegistryImage{image(toolRepo, four)})
}

func TestStoreRegistryReportFailsOnValkey(t *testing.T) {
	for _, fail := range []func(goredis.Cmder) bool{
		on("get", imagedata.RegistryAccessKey), on(hgetall, imagedata.RegistryKey), on("set", imagedata.RegistryAccessKey),
	} {
		e := newEnv(t)
		c := e.pass(t, registryPods()...)
		e.rdb.AddHook(&hook{fail: fail})
		if err := c.StoreRegistryReport(t.Context(), report(imagedata.AccessGranted)); err == nil {
			t.Fatal("the report was stored without Valkey")
		}
	}
}

func access(t *testing.T, c *images.Collector) images.RegistryAccessData {
	t.Helper()
	return body[images.RegistryAccessData](t, serve(t, c, imageshandler.GetRegistryAccess, registryURL, ""), http.StatusOK).Data
}

func TestRegistryAccess(t *testing.T) {
	e := newEnv(t)
	same(t, "reader off", access(t, e.collector()), images.RegistryAccessData{State: "off", Namespace: releaseNS})

	e.account = readerSA
	c := e.collector()
	wantState := func(what, state string) {
		t.Helper()
		if got := access(t, c); got.State != state || got.ServiceAccount != readerSA || got.Namespace != releaseNS {
			t.Fatalf("%s: access = %+v, want state %q", what, got, state)
		}
	}
	wantState("nothing reported", statePending)
	store(t, c, report(imagedata.AccessGranted))
	wantState("granted for a reference the config no longer holds", statePending)
	e.secret = secretRef()
	wantState("granted for the configured reference", imagedata.AccessGranted)
	same(t, "the reference", access(t, c).Secret, secretRef())
	e.secret = &telarkconfig.SecretRef{Namespace: secretNS, Name: "other"}
	wantState("another reference", statePending)
	store(t, c, &imagedata.RegistryReport{Access: imagedata.RegistryAccess{State: imagedata.AccessUnset}})
	wantState("unset reported for a configured reference", statePending)
	e.secret = nil
	wantState("no reference", imagedata.AccessUnset)

	e.secretErr = errInjected
	wantUnavailable(t, serve(t, c, imageshandler.GetRegistryAccess, registryURL, ""))
	e.secretErr = nil
	e.rdb.AddHook(&hook{fail: on("get", imagedata.RegistryAccessKey)})
	wantUnavailable(t, serve(t, c, imageshandler.GetRegistryAccess, registryURL, ""))
}

func post(t *testing.T, c *images.Collector, payload string) *httptest.ResponseRecorder {
	t.Helper()
	imageshandler.InitService(c)
	t.Cleanup(func() { imageshandler.InitService(nil) })
	w := httptest.NewRecorder()
	imageshandler.PostRegistryResults(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, resultsURL, strings.NewReader(payload)))
	return w
}

func TestRegistryHandlers(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, registryPods()...)
	for _, handler := range []http.HandlerFunc{imageshandler.GetRegistryAccess, imageshandler.GetRegistryWork, imageshandler.GetApplication} {
		wantUnavailable(t, serve(t, nil, handler, listURL+"/application?name=shop", ""))
	}
	wantUnavailable(t, post(t, nil, "{}"))
	if got := body[imagedata.RegistryWork](t, serve(t, c, imageshandler.GetRegistryWork, workURL, ""), http.StatusOK); len(got.Data.Images) != two {
		t.Fatalf("work = %+v", got.Data)
	}
	for payload, want := range map[string]string{
		"{":                           "registry report refused: unexpected EOF",
		`{"access":{"state":"open"}}`: "registry report refused: unknown access state",
	} {
		if got := body[any](t, post(t, c, payload), http.StatusBadRequest).Message; got != want {
			t.Fatalf("%s: message = %q, want %q", payload, got, want)
		}
	}
	unlisted := mustJSON(t, report(imagedata.AccessGranted, result(localRepo, five, imagedata.RegistryOK)))
	if got := body[any](t, post(t, c, unlisted), http.StatusBadRequest).Message; got != "registry report refused: "+unissued {
		t.Fatalf("message = %q, want the unlisted version refused", got)
	}
	ok := mustJSON(t, report(imagedata.AccessGranted, result(nginx, one, imagedata.RegistryOK)))
	if got := body[any](t, post(t, c, ok), http.StatusOK).Message; got != "registry report stored" {
		t.Fatalf("message = %q", got)
	}
	if got, _ := e.registryMeta(t, nginx, one); got.State != imagedata.RegistryOK {
		t.Fatalf("stored = %+v", got)
	}
	e.rdb.AddHook(&hook{fail: on("set", imagedata.RegistryAccessKey)})
	wantUnavailable(t, post(t, c, ok))
	e.rdb.AddHook(&hook{fail: on("get", imagedata.RegistryIssuedKey)})
	wantUnavailable(t, post(t, c, ok))
}

func TestRepositoryShowsRegistryMetadataAndHowFarBehind(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, inventory()...)
	store(t, c, report(imagedata.AccessUnset, imagedata.RegistryResult{
		RegistryImage: image(nginx, two), Meta: imagedata.RegistryMeta{State: imagedata.RegistryOK, Created: hourSec, Source: sourceURL},
	}))
	e.rdb.HSet(t.Context(), imagedata.RegistryKey, imagedata.RegistryField(nginx, digest(one)), brokenJSON)
	data := repository(t, c).Data
	if data.RegistryURL != "https://hub.docker.com/_/nginx" || len(data.Versions) != two || !data.OrderKnown {
		t.Fatalf("repository = %+v", data)
	}
	newest, older := data.Versions[none], data.Versions[one]
	if newest.Registry != nil || *newest.Behind != none {
		t.Fatalf("newest = %+v", newest)
	}
	if older.Registry == nil || older.Registry.Created != hourSec || older.Registry.Source != sourceURL || *older.Behind != one {
		t.Fatalf("older = %+v, registry %+v", older, older.Registry)
	}

	// The newest version stopped: the one still running trails nothing that runs.
	stopped := e.pass(t, deployed(nsPay, api, one, app(nginx125, two)))
	for _, v := range repository(t, stopped).Data.Versions {
		if *v.Behind != none {
			t.Fatalf("%s is %d behind, want 0", v.Digest, *v.Behind)
		}
	}
	e.rdb.AddHook(&hook{fail: on("hmget", imagedata.RegistryKey)})
	wantUnavailable(t, serve(t, stopped, imageshandler.GetRepository, repositoryURL(nginx), ""))
}

func TestRepositoryWithoutAReadableVersionAsksNoMetadata(t *testing.T) {
	e := newEnv(t)
	c := e.pass(t, webPod(one, nginx127, one))
	e.rdb.HSet(t.Context(), imagedata.RepositoryKey(nginx), digest(one), brokenJSON)
	e.rdb.AddHook(&hook{fail: on("hmget", imagedata.RegistryKey)})
	if got := repository(t, c).Data.Versions; len(got) != none {
		t.Fatalf("versions = %+v", got)
	}
}

func TestRegistryPage(t *testing.T) {
	for repo, want := range map[string]string{
		nginx:                       "https://hub.docker.com/_/nginx",
		"docker.io/grafana/grafana": "https://hub.docker.com/r/grafana/grafana",
		"quay.io/cilium/cilium":     "https://quay.io/repository/cilium/cilium",
		toolRepo:                    "https://ghcr.io/acme/tool",
	} {
		if got := images.RegistryPage(repo); got != want {
			t.Fatalf("RegistryPage(%s) = %s, want %s", repo, got, want)
		}
	}
}

func TestRegistryPullsKeepsWhatAScanMayPull(t *testing.T) {
	e := newEnv(t)
	asked := pullsURL + "?" + url.Values{"repository": {nginx, privateRepo, "ghcr.io/acme/never-ran"}}.Encode()
	wantUnavailable(t, serve(t, e.pass(t, scanPods()...), imageshandler.GetRegistryPulls, asked, ""))

	for _, tt := range []struct{ skip, want []string }{
		{nil, []string{nginx, privateRepo}}, {[]string{privateHost}, []string{nginx}},
	} {
		e.scanning = scanningOn(tt.skip...)
		got := body[imagedata.ScanPulls](t, serve(t, e.collector(), imageshandler.GetRegistryPulls, asked, ""), http.StatusOK)
		same(t, "pullable", got.Data.Repositories, tt.want)
	}

	e.scanningErr = errInjected
	wantUnavailable(t, serve(t, e.collector(), imageshandler.GetRegistryPulls, asked, ""))
	e.scanningErr = nil
	e.rdb.AddHook(&hook{fail: on("hkeys", imagedata.SummaryKey)})
	wantUnavailable(t, serve(t, e.collector(), imageshandler.GetRegistryPulls, asked, ""))
}
