package imageusage_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/core/images"
	"github.com/telark/telark/services/discovery/internal/core/imageusage"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
)

const (
	compareURL  = "/api/v1/inventory/repository/compare?"
	etagHeader  = "ETag"
	unavailable = "image inventory unavailable, retry later"
)

func target(repository, a, b, workload string) string {
	return compareURL + url.Values{"name": {repository}, "a": {a}, "b": {b}, "workload": {workload}}.Encode()
}

func serve(t *testing.T, e *env, s *imageusage.Sampler, target, ifNoneMatch string) *httptest.ResponseRecorder {
	t.Helper()
	imageshandler.InitUsage(s)
	imageshandler.InitService(images.New(images.Settings{Redis: e.rdb, Excluded: e.sees}))
	t.Cleanup(func() {
		imageshandler.InitUsage(nil)
		imageshandler.InitService(nil)
	})
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, http.NoBody)
	r.Header.Set("If-None-Match", ifNoneMatch)
	w := httptest.NewRecorder()
	imageshandler.CompareVersions(w, r)
	return w
}

func TestCompareVersions(t *testing.T) {
	e := newEnv(t)
	e.seed(t, webSeries(one), span(before, enough, steady(mem100)))
	e.seed(t, webSeries(two), span(after, enough, steady(mem120)))
	w := serve(t, e, e.sampler(), target(nginx, digest(one), digest(two), webRef), "")
	var answer struct {
		Message string                 `json:"message"`
		Data    imageusage.CompareData `json:"data"`
	}
	decodeJSON(t, w.Body.String(), &answer)
	if w.Code != http.StatusOK || answer.Message != "image versions compared" || answer.Data.Tier != tierBefore ||
		verdict(t, &answer.Data, memory).Outcome != higher || w.Header().Get(etagHeader) == "" {
		t.Fatalf("status %d, body %s", w.Code, w.Body.String())
	}
	again := serve(t, e, e.sampler(), target(nginx, digest(one), digest(two), webRef), "W/"+w.Header().Get(etagHeader))
	if again.Code != http.StatusNotModified || again.Body.Len() != none {
		t.Errorf("status %d with %d bytes for a matching If-None-Match, want 304 without a body", again.Code, again.Body.Len())
	}
}

func TestCompareVersionsReadsOneVersion(t *testing.T) {
	e := newEnv(t)
	e.seed(t, webSeries(one), span(after, enough, steady(mem100)))
	w := serve(t, e, e.sampler(), target(nginx, digest(one), "", ""), "")
	var answer struct {
		Data imageusage.CompareData `json:"data"`
	}
	decodeJSON(t, w.Body.String(), &answer)
	if w.Code != http.StatusOK || answer.Data.B != "" || answer.Data.Sides.A.Hours != enough || len(answer.Data.Verdicts) != none {
		t.Errorf("status %d, body %s, want a's hours alone", w.Code, w.Body.String())
	}
}

func TestCompareVersionsRefusals(t *testing.T) {
	tests := map[string]struct {
		target  string
		arrange func(e *env) *imageusage.Sampler
		status  int
		message string
	}{
		"a repository that is not normalized": {target("nginx", digest(one), digest(two), ""), (*env).sampler, http.StatusBadRequest,
			"name must be a normalized image repository of at most 255 characters"},
		"one digest twice": {target(nginx, digest(one), digest(one), ""), (*env).sampler, http.StatusBadRequest,
			"a must be a digest of the repository, and b another one when given"},
		"no a": {target(nginx, "", digest(two), ""), (*env).sampler, http.StatusBadRequest,
			"a must be a digest of the repository, and b another one when given"},
		"a workload that does not run both": {target(nginx, digest(one), digest(two), webRef), (*env).sampler, http.StatusNotFound,
			"workload does not run the versions asked for"},
		"before the sampler exists": {target(nginx, digest(one), digest(two), ""), func(*env) *imageusage.Sampler { return nil },
			http.StatusServiceUnavailable, unavailable},
		"Valkey down": {target(nginx, digest(one), digest(two), ""), func(e *env) *imageusage.Sampler {
			e.failOn("smembers", imagedata.UsageRepositoryKeyPrefix)
			return e.sampler()
		}, http.StatusServiceUnavailable, unavailable},
		"the scans unreadable": {target(nginx, digest(one), "", ""), func(e *env) *imageusage.Sampler {
			e.seed(t, webSeries(one), span(after, enough, steady(mem100)))
			e.failOn("hmget", imagedata.RepositoryKey(nginx))
			return e.sampler()
		}, http.StatusServiceUnavailable, unavailable},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			w := serve(t, e, tc.arrange(e), tc.target, "")
			var answer struct {
				Message string `json:"message"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || w.Code != tc.status || answer.Message != tc.message {
				t.Errorf("status %d, body %s (%v), want %d %q", w.Code, w.Body.String(), err, tc.status, tc.message)
			}
		})
	}
}
