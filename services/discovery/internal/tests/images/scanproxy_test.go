package images_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/core/images"
	imageshandler "github.com/telark/telark/services/discovery/internal/handlers/images"
)

const (
	findingsURL   = "/api/v1/inventory/scan/findings?"
	diffURL       = "/api/v1/inventory/scan/diff?"
	scanURL       = "/api/v1/inventory/scan"
	hiddenRepo    = "registry.example.com/hidden/repo"
	safeLink      = "https://avd.example.com/CVE-1"
	scannerDown   = "image scanner unreachable, retry later"
	noVersion     = "image version not found"
	notScanned    = "image version not scanned"
	paused        = "image scanning is paused in the settings"
	scannerOff    = "image scanning is off: the scanner is not deployed"
	badFindings   = "digest must be a sha256 digest, offset 0 or more, limit 1 to 500, severity CRITICAL, HIGH, MEDIUM, LOW or UNKNOWN"
	badDiff       = "a and b must be two different sha256 digests"
	badScan       = "the body must hold a normalized image repository and a sha256 digest"
	maxText       = 512
	scannerCalls  = "calls to the scanner"
	wrongPassword = "scanner-secret"
)

// peer is a scanner that answers one status and payload and records what it was asked.
type peer struct {
	status int
	data   any
	asked  []string
}

func (p *peer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.asked = append(p.asked, r.Method+" "+r.URL.Path)
	w.WriteHeader(p.status)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": p.data, "message": wrongPassword})
}

// scanEnv holds nginx at digests one and two, and redis at three in an excluded namespace.
func scanEnv(t *testing.T, p *peer) (*env, *images.Collector) {
	t.Helper()
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	e := newEnv(t)
	e.excluded = []string{nsSystem}
	e.scanning = scanningOn()
	e.scanner = clients.NewScannerClient(server.URL, "key")
	return e, e.pass(t, webPod(one, nginx127, one), deployed(nsPay, api, one, app(nginx127, two)),
		deployed(nsSystem, proxy, one, app(redis74, three)))
}

func findingsTarget(repository, digest, more string) string {
	return findingsURL + url.Values{"name": {repository}, "digest": {digest}}.Encode() + more
}

func diffTarget(repository, a, b string) string {
	return diffURL + url.Values{"name": {repository}, "a": {a}, "b": {b}}.Encode()
}

func ask(t *testing.T, c *images.Collector, repository, digest string) *httptest.ResponseRecorder {
	t.Helper()
	imageshandler.InitService(c)
	t.Cleanup(func() { imageshandler.InitService(nil) })
	payload, _ := json.Marshal(imagedata.RegistryImage{Repository: repository, Digest: digest})
	w := httptest.NewRecorder()
	imageshandler.PostScan(w, httptest.NewRequestWithContext(t.Context(), http.MethodPost, scanURL, strings.NewReader(string(payload))))
	return w
}

func scannedPage(items ...imagedata.ScanFinding) imagedata.ScanFindingsPage {
	return imagedata.ScanFindingsPage{
		Digest: digest(three), Items: items, Total: len(items),
		Summary: imagedata.ScanSummary{Repository: hiddenRepo, State: imagedata.ScanScanned, Findings: &imagedata.ScanTotals{Total: len(items)}},
	}
}

func TestFindingsNeverNameTheScannersRepository(t *testing.T) {
	p := &peer{status: http.StatusOK, data: scannedPage(
		imagedata.ScanFinding{ID: "CVE-1", URL: safeLink}, imagedata.ScanFinding{ID: "CVE-2", URL: "javascript:alert(1)"})}
	_, c := scanEnv(t, p)
	w := serve(t, c, imageshandler.GetScanFindings, findingsTarget(nginx, digest(one), "&limit=500&severity=HIGH"), "")
	if strings.Contains(w.Body.String(), hiddenRepo) {
		t.Errorf("the answer names the scanner's repository: %s", w.Body)
	}
	got := body[imagedata.ScanFindingsPage](t, w, http.StatusOK).Data
	same(t, "repository and digest", []string{got.Summary.Repository, got.Digest}, []string{nginx, digest(one)})
	same(t, "links", []string{got.Items[none].URL, got.Items[one].URL}, []string{safeLink, ""})
}

func TestScanDiffDropsUnsafeLinks(t *testing.T) {
	group := imagedata.ScanDiffGroup{Total: one, Items: []imagedata.ScanFinding{{ID: "CVE-1", URL: "http://example.com"}}}
	p := &peer{status: http.StatusOK, data: imagedata.ScanDiff{Introduced: group, Resolved: group, Unchanged: group}}
	_, c := scanEnv(t, p)
	got := body[imagedata.ScanDiff](t, serve(t, c, imageshandler.GetScanDiff, diffTarget(nginx, digest(one), digest(two)), ""), http.StatusOK).Data
	for name, g := range map[string]imagedata.ScanDiffGroup{"introduced": got.Introduced, "resolved": got.Resolved, "unchanged": got.Unchanged} {
		same(t, name, []any{len(g.Items), g.Items[none].URL}, []any{one, ""})
	}
}

func TestScanRoutesHideWhatTheInventoryDoesNotShow(t *testing.T) {
	p := &peer{status: http.StatusOK, data: scannedPage()}
	_, c := scanEnv(t, p)
	for name, w := range map[string]*httptest.ResponseRecorder{
		"findings of an excluded repository": serve(t, c, imageshandler.GetScanFindings, findingsTarget(redisRepo, digest(three), ""), ""),
		"findings of another's digest":       serve(t, c, imageshandler.GetScanFindings, findingsTarget(nginx, digest(three), ""), ""),
		"diff with another's digest":         serve(t, c, imageshandler.GetScanDiff, diffTarget(nginx, digest(one), digest(three)), ""),
		"scan of an excluded repository":     ask(t, c, redisRepo, digest(three)),
		"scan of another's digest":           ask(t, c, nginx, digest(three)),
	} {
		same(t, name, body[any](t, w, http.StatusNotFound).Message, noVersion)
	}
	same(t, scannerCalls, p.asked, []string(nil))
}

func TestScanRoutesRefuseBadInput(t *testing.T) {
	p := &peer{status: http.StatusOK}
	_, c := scanEnv(t, p)
	const tag = "latest"
	for target, message := range map[string]string{
		findingsTarget(nginx, tag, ""):                        badFindings,
		findingsTarget(nginx, digest(one), "&offset=-1"):      badFindings,
		findingsTarget(nginx, digest(one), "&offset=x"):       badFindings,
		findingsTarget(nginx, digest(one), "&limit=0"):        badFindings,
		findingsTarget(nginx, digest(one), "&limit=501"):      badFindings,
		findingsTarget(nginx, digest(one), "&severity=WORST"): badFindings,
		findingsTarget("nginx", digest(one), ""):              badName,
	} {
		same(t, target, body[any](t, serve(t, c, imageshandler.GetScanFindings, target, ""), http.StatusBadRequest).Message, message)
	}
	for target, message := range map[string]string{
		diffTarget(nginx, digest(one), tag): badDiff, diffTarget(nginx, tag, digest(one)): badDiff,
		diffTarget(nginx, digest(one), digest(one)): badDiff, diffTarget("nginx", digest(one), digest(two)): badName,
	} {
		same(t, target, body[any](t, serve(t, c, imageshandler.GetScanDiff, target, ""), http.StatusBadRequest).Message, message)
	}
	same(t, "a scan of a tag", body[any](t, ask(t, c, nginx, tag), http.StatusBadRequest).Message, badScan)
	same(t, "a scan of a short name", body[any](t, ask(t, c, "nginx", digest(one)), http.StatusBadRequest).Message, badScan)
	same(t, scannerCalls, p.asked, []string(nil))
}

func TestScanRoutesMapTheScannersAnswer(t *testing.T) {
	failed := scannedPage()
	failed.Summary.State = imagedata.ScanFailed
	cases := map[string]struct {
		peer                 peer
		code, scanCode       int
		message, scanMessage string
	}{
		"not scanned": {peer{status: http.StatusNotFound}, http.StatusNotFound, http.StatusNotFound, notScanned, noVersion},
		"paused":      {peer{status: http.StatusConflict}, http.StatusConflict, http.StatusConflict, paused, paused},
		"broken": {peer{status: http.StatusInternalServerError}, http.StatusServiceUnavailable, http.StatusServiceUnavailable,
			scannerDown, scannerDown},
		"a failed scan": {peer{status: http.StatusOK, data: failed}, http.StatusNotFound, http.StatusAccepted, notScanned, "image scan queued"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, c := scanEnv(t, &tc.peer)
			read := serve(t, c, imageshandler.GetScanFindings, findingsTarget(nginx, digest(one), ""), "")
			same(t, "findings", body[any](t, read, tc.code).Message, tc.message)
			queued := ask(t, c, nginx, digest(one))
			same(t, "scan", body[any](t, queued, tc.scanCode).Message, tc.scanMessage)
			for _, w := range []*httptest.ResponseRecorder{read, queued} {
				same(t, "Retry-After", w.Header().Get("Retry-After") == retryAfter, w.Code == http.StatusServiceUnavailable)
				same(t, "the scanner's words", strings.Contains(w.Body.String(), wrongPassword), false)
			}
		})
	}
	_, c := scanEnv(t, &peer{status: http.StatusInternalServerError})
	same(t, "diff", body[any](t, serve(t, c, imageshandler.GetScanDiff, diffTarget(nginx, digest(one), digest(two)), ""),
		http.StatusServiceUnavailable).Message, scannerDown)
}

func TestPostScanFollowsTheSettings(t *testing.T) {
	p := &peer{status: http.StatusAccepted}
	e, c := scanEnv(t, p)
	e.scanning = scanningOn("docker.io")
	same(t, "a skipped registry", body[any](t, ask(t, c, nginx, digest(one)), http.StatusConflict).Message, "the settings skip this image's registry")
	e.scanning = scanningOn()
	e.scanning.Enabled = false
	same(t, "scanning paused", body[any](t, ask(t, c, nginx, digest(one)), http.StatusConflict).Message, paused)
	e.scanningErr = errInjected
	wantUnavailable(t, ask(t, c, nginx, digest(one)))
	same(t, scannerCalls, p.asked, []string(nil))
}

func TestScanRoutesWithoutAScannerOrAnInventory(t *testing.T) {
	e := newEnv(t)
	off := e.pass(t, webPod(one, nginx127, one))
	target := findingsTarget(nginx, digest(one), "")
	same(t, "no scanner", body[any](t, serve(t, off, imageshandler.GetScanFindings, target, ""), http.StatusServiceUnavailable).Message, scannerOff)
	wantUnavailable(t, serve(t, nil, imageshandler.GetScanFindings, target, ""))
	wantUnavailable(t, ask(t, nil, nginx, digest(one)))

	broken, c := scanEnv(t, &peer{status: http.StatusOK, data: scannedPage()})
	broken.excludedErr = errInjected
	wantUnavailable(t, serve(t, c, imageshandler.GetScanFindings, target, ""))
	broken.excludedErr = nil
	broken.rdb.AddHook(&hook{fail: on("hmget", imagedata.RepositoryKey(nginx))})
	wantUnavailable(t, serve(t, c, imageshandler.GetScanFindings, target, ""))
}

const topScore = 9.9

func longest(n int) []imagedata.ScanFinding {
	text := strings.Repeat("x", maxText)
	items := make([]imagedata.ScanFinding, n)
	for i := range items {
		items[i] = imagedata.ScanFinding{
			ID: text, Package: text, Version: text, FixedVersion: text, Severity: imagedata.SeverityCritical, SeveritySource: text,
			Status: text, Title: text, URL: text, Type: text, Target: text, FirstSeenAt: farFuture, Score: topScore,
		}
	}
	return items
}

// Each text is at most 512 bytes as JSON, so plain letters stand for the largest answer the scanner sends.
func TestTheLargestScanAnswersFit(t *testing.T) {
	_, c := scanEnv(t, &peer{status: http.StatusOK, data: scannedPage(longest(imagedata.MaxScanPage)...)})
	w := serve(t, c, imageshandler.GetScanFindings, findingsTarget(nginx, digest(one), "&limit=500"), "")
	page := body[imagedata.ScanFindingsPage](t, w, http.StatusOK)
	same(t, "page", len(page.Data.Items), imagedata.MaxScanPage)

	group := imagedata.ScanDiffGroup{Items: longest(imagedata.MaxScanDiffItems)}
	_, c = scanEnv(t, &peer{status: http.StatusOK, data: imagedata.ScanDiff{Introduced: group, Resolved: group, Unchanged: group}})
	diff := body[imagedata.ScanDiff](t, serve(t, c, imageshandler.GetScanDiff, diffTarget(nginx, digest(one), digest(two)), ""), http.StatusOK)
	same(t, "diff", len(diff.Data.Unchanged.Items), imagedata.MaxScanDiffItems)
}
