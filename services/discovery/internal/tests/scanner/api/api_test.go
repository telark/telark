package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	scannerclient "github.com/telark/telark/internal/rest/clients/scanner"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/discovery/internal/scanner/api"
	"github.com/telark/telark/services/discovery/internal/tests/scanner/testutil"
)

const (
	none = iota
	one
	two
	three

	first, second = "a", "b"
)

const (
	key  = "edge-key"
	base = "/api/v1/"
)

type fake struct {
	conf    telarkconfig.ScanningConfig
	held    bool
	err     error
	reports map[string]*imagedata.ScanReport
	waiting []string
	given   []imagedata.ScanPullToken
}

func (f *fake) Queue(context.Context, imagedata.RegistryImage) (bool, error) { return f.held, f.err }

func (f *fake) Config(context.Context) (telarkconfig.ScanningConfig, error) { return f.conf, nil }

func (f *fake) Report(digest string) (*imagedata.ScanReport, error) { return f.reports[digest], f.err }

func (f *fake) Waiting() []string { return f.waiting }

func (f *fake) Answer(given imagedata.ScanPullToken) bool {
	f.given = append(f.given, given)
	return given.Token == "t0ken"
}

func handler(f *fake) http.Handler {
	return api.NewServer(api.Settings{Scans: f, Reports: f, Pulls: f, SigningKey: key, Ready: func() bool { return f.held }}).Handler
}

func call(t *testing.T, f *fake, method, target, body string) (status int, data json.RawMessage) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, base+target, strings.NewReader(body))
	signature, _ := xauthz.SignRequest(key, method, base+target, []byte(body), time.Now())
	req.Header.Set(imagedata.ScanSignatureHeader, signature)
	w := httptest.NewRecorder()
	handler(f).ServeHTTP(w, req)
	var answer struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil {
		t.Fatalf("%s: %v", w.Body.String(), err)
	}
	return w.Code, answer.Data
}

func scanned(digest string, findings ...imagedata.ScanFinding) *imagedata.ScanReport {
	return &imagedata.ScanReport{Digest: digest, Summary: imagedata.ScanSummary{State: imagedata.ScanScanned}, Findings: findings}
}

func TestEveryRouteButTheProbesNeedsASignature(t *testing.T) {
	h := handler(&fake{})
	routes := map[string]string{
		"scans/diff": http.MethodGet, "scans/" + testutil.Digest(first) + "/findings": http.MethodGet, "scans": http.MethodPost,
		"pulls": http.MethodGet, "pulls?": http.MethodPost,
	}
	for target, method := range routes {
		other, _ := xauthz.SignRequest("another key", method, base+target, nil, time.Now())
		late, _ := xauthz.SignRequest(key, method, base+target, nil, time.Now().Add(-time.Hour))
		elsewhere, _ := xauthz.SignRequest(key, method, base+"x", nil, time.Now())
		for _, signature := range []string{"", "x.1", other, late, elsewhere} {
			req := httptest.NewRequestWithContext(t.Context(), method, base+target, http.NoBody)
			req.Header.Set(imagedata.ScanSignatureHeader, signature)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with %q: %d", method, target, signature, w.Code)
			}
		}
	}
	for target, want := range map[string]int{"status/live": http.StatusOK, "status/ready": http.StatusServiceUnavailable} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, base+target, http.NoBody))
		if w.Code != want {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
}

func TestAReplayedRequestIsRefused(t *testing.T) {
	h := handler(&fake{})
	signature, _ := xauthz.SignRequest(key, http.MethodGet, base+"pulls", nil, time.Now())
	for _, want := range []int{http.StatusOK, http.StatusUnauthorized} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, base+"pulls", http.NoBody)
		req.Header.Set(imagedata.ScanSignatureHeader, signature)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("status = %d, want %d", w.Code, want)
		}
	}
}

func TestFindingsArePaged(t *testing.T) {
	digest := testutil.Digest(first)
	f := &fake{reports: map[string]*imagedata.ScanReport{digest: scanned(digest,
		imagedata.ScanFinding{ID: "1", Severity: imagedata.SeverityHigh}, imagedata.ScanFinding{ID: "2", Severity: imagedata.SeverityLow},
		imagedata.ScanFinding{ID: "3", Severity: imagedata.SeverityLow})}}
	tests := []struct {
		query string
		total int
		ids   string
	}{{"", three, "123"}, {"?offset=1&limit=1", three, "2"}, {"?offset=9", three, ""}, {"?limit=0", three, ""},
		{"?severity=LOW&limit=9999", two, "23"}}
	for _, tt := range tests {
		f.reports[digest].Findings = []imagedata.ScanFinding{
			{ID: "1", Severity: imagedata.SeverityHigh}, {ID: "2", Severity: imagedata.SeverityLow}, {ID: "3", Severity: imagedata.SeverityLow}}
		status, data := call(t, f, http.MethodGet, "scans/"+digest+"/findings"+tt.query, "")
		var page imagedata.ScanFindingsPage
		if err := json.Unmarshal(data, &page); err != nil {
			t.Fatal(err)
		}
		if status != http.StatusOK || page.Total != tt.total || ids(page.Items) != tt.ids || page.Items == nil || page.Digest != digest {
			t.Errorf("%q: %d %+v", tt.query, status, page)
		}
	}
}

func ids(items []imagedata.ScanFinding) string {
	all := make([]string, len(items))
	for i := range items {
		all[i] = items[i].ID
	}
	return strings.Join(all, "")
}

func TestFindingsRefusals(t *testing.T) {
	digest := testutil.Digest(first)
	f := &fake{reports: map[string]*imagedata.ScanReport{digest: scanned(digest)}}
	for target, want := range map[string]int{
		"?offset=-1": http.StatusBadRequest, "?limit=x": http.StatusBadRequest, "?severity=BAD": http.StatusBadRequest,
	} {
		if status, _ := call(t, f, http.MethodGet, "scans/"+digest+"/findings"+target, ""); status != want {
			t.Errorf("%s: %d", target, status)
		}
	}
	if status, _ := call(t, f, http.MethodGet, "scans/latest/findings", ""); status != http.StatusBadRequest {
		t.Errorf("a tag: %d", status)
	}
	if status, _ := call(t, f, http.MethodGet, "scans/"+testutil.Digest(second)+"/findings", ""); status != http.StatusNotFound {
		t.Errorf("an unknown version: %d", status)
	}
	f.err = errors.New("disk")
	if status, _ := call(t, f, http.MethodGet, "scans/"+digest+"/findings", ""); status != http.StatusInternalServerError {
		t.Errorf("a broken volume: %d", status)
	}
}

func TestDiffComparesScannedVersions(t *testing.T) {
	a, b, unsupported := testutil.Digest(first), testutil.Digest(second), testutil.Digest("c")
	f := &fake{reports: map[string]*imagedata.ScanReport{
		a: scanned(a), b: scanned(b, imagedata.ScanFinding{ID: "1"}),
		unsupported: {Digest: unsupported, Summary: imagedata.ScanSummary{State: imagedata.ScanUnsupported}},
	}}
	status, data := call(t, f, http.MethodGet, "scans/diff?a="+a+"&b="+b, "")
	var diff imagedata.ScanDiff
	if err := json.Unmarshal(data, &diff); err != nil || status != http.StatusOK || diff.Introduced.Total != one || diff.Resolved.Items == nil {
		t.Fatalf("%d %+v %v", status, diff, err)
	}
	for target, want := range map[string]int{
		"a=x&b=" + b: http.StatusBadRequest, "a=" + a: http.StatusBadRequest, "a=" + a + "&b=" + unsupported: http.StatusNotFound,
	} {
		if status, _ := call(t, f, http.MethodGet, "scans/diff?"+target, ""); status != want {
			t.Errorf("%s: %d, want %d", target, status, want)
		}
	}
}

func TestManualScanIsQueued(t *testing.T) {
	body := `{"repository":"` + testutil.Repository + `","digest":"` + testutil.Digest(first) + `"}`
	on := telarkconfig.ScanningConfig{Enabled: true}
	tests := []struct {
		name string
		f    *fake
		body string
		want int
	}{
		{"queued", &fake{conf: on, held: true}, body, http.StatusAccepted},
		{"unknown", &fake{conf: on}, body, http.StatusNotFound},
		{"paused", &fake{held: true}, body, http.StatusConflict},
		{"no digest", &fake{conf: on, held: true}, `{"digest":"latest"}`, http.StatusBadRequest},
		{"no json", &fake{conf: on, held: true}, `{`, http.StatusBadRequest},
		{"valkey away", &fake{conf: on, err: errors.New("down")}, body, http.StatusInternalServerError},
		{"too long", &fake{conf: on}, strings.Repeat("x", 65<<10), http.StatusRequestEntityTooLarge},
	}
	for _, tt := range tests {
		if status, _ := call(t, tt.f, http.MethodPost, "scans", tt.body); status != tt.want {
			t.Errorf("%s: %d, want %d", tt.name, status, tt.want)
		}
	}
}

// The registry reader's client against the real routes.
func TestTheReaderAnswersPulls(t *testing.T) {
	f := &fake{waiting: []string{testutil.Private}}
	server := httptest.NewServer(handler(f))
	defer server.Close()
	client := scannerclient.New(server.URL, key)
	if waiting, err := client.Pulls(t.Context()); err != nil || len(waiting) != one || waiting[none] != testutil.Private {
		t.Fatalf("waiting = %v, err = %v", waiting, err)
	}
	if err := client.AnswerPull(t.Context(), imagedata.ScanPullToken{Repository: testutil.Private, Token: "t0ken"}); err != nil {
		t.Fatal(err)
	}
	if err := client.AnswerPull(t.Context(), imagedata.ScanPullToken{Repository: testutil.Private}); err == nil {
		t.Fatal("a refused answer went unnoticed")
	}
	if status, _ := call(t, f, http.MethodPost, "pulls", "{"); status != http.StatusBadRequest {
		t.Fatalf("status = %d", status)
	}
	if _, err := scannerclient.New(server.URL, "another key").Pulls(t.Context()); err == nil {
		t.Fatal("another key was let in")
	}
}
