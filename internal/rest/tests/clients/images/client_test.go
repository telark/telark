package images

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	imagedata "github.com/telark/telark/internal/data/images"
	imagesclient "github.com/telark/telark/internal/rest/clients/images"
)

const (
	workPath    = "/api/v1/inventory/registry/work"
	resultsPath = "/api/v1/inventory/registry/results"
	pullsPath   = "/api/v1/inventory/registry/pulls"
	workBody    = `{"status":200,"data":{"secret":{"namespace":"team-a","name":"regcred"},` +
		`"images":[{"repository":"ghcr.io/a/b","digest":"sha256:1"}]}}`
	repository  = "ghcr.io/a/b"
	oneImage    = 1
	first       = 0
	refusedBody = `{"status":400,"message":"registry report refused: unknown access state"}`
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type call struct{ method, body string }

// discovery answers one path with a status and a body, and records the method and body it was asked with.
func discovery(t *testing.T, path string, status int, body string) *call {
	t.Helper()
	got := new(call)
	prev := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = prev })
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != path {
			t.Errorf("path = %s, want %s", r.URL.Path, path)
		}
		got.method = r.Method
		if r.Body != nil {
			sent, _ := io.ReadAll(r.Body)
			got.body = string(sent)
		}
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewBufferString(body))}, nil
	})
	return got
}

func TestRegistryWork(t *testing.T) {
	got := discovery(t, workPath, http.StatusOK, workBody)
	work, err := imagesclient.NewClient().RegistryWork()
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodGet || work.Secret == nil || work.Secret.Name != "regcred" || len(work.Images) != oneImage ||
		work.Images[first].Repository != "ghcr.io/a/b" {
		t.Fatalf("%s work = %+v", got.method, work)
	}
}

func TestReportRegistry(t *testing.T) {
	report := &imagedata.RegistryReport{Access: imagedata.RegistryAccess{State: imagedata.AccessUnset},
		Results: []imagedata.RegistryResult{{RegistryImage: imagedata.RegistryImage{Repository: "ghcr.io/a/b", Digest: "sha256:1"}}}}
	got := discovery(t, resultsPath, http.StatusOK, `{"status":200}`)
	if err := imagesclient.NewClient().ReportRegistry(report); err != nil || got.method != http.MethodPost {
		t.Fatalf("%s report = %v", got.method, err)
	}
	// The image fields sit on the result itself, where discovery reads them.
	var sent imagedata.RegistryReport
	if err := json.Unmarshal([]byte(got.body), &sent); err != nil || len(sent.Results) != oneImage ||
		sent.Results[first].RegistryImage != report.Results[first].RegistryImage {
		t.Fatalf("sent %s (%v)", got.body, err)
	}
	discovery(t, resultsPath, http.StatusBadRequest, refusedBody)
	err := imagesclient.NewClient().ReportRegistry(report)
	if want := "registry report refused: HTTP 400: " + refusedBody; err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %s", err, want)
	}
}

func TestRegistryPulls(t *testing.T) {
	got := discovery(t, pullsPath, http.StatusOK, `{"status":200,"data":{"repositories":["ghcr.io/a/b"]}}`)
	allowed, err := imagesclient.NewClient().RegistryPulls([]string{repository, "c&d"})
	if err != nil || got.method != http.MethodGet || len(allowed.Repositories) != oneImage || allowed.Repositories[first] != repository {
		t.Fatalf("%s allowed = %+v (%v)", got.method, allowed, err)
	}
}
