package scanner_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/internal/rest/clients/scanner"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
)

const (
	key  = "edge-key"
	none = 0
	one  = 1
)

func TestClientSignsAndSendsNoServiceToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Service-Token") != "" || r.URL.Path != "/api/v1/pulls" ||
			!xauthz.NewRequestVerifier(key).Verify(r.Method, r.URL.RequestURI(), nil, r.Header.Get(imagedata.ScanSignatureHeader), time.Now()) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"repositories":["ghcr.io/a/b"]}}`))
	}))
	waiting, err := scanner.New(server.URL, key).Pulls(t.Context())
	if err != nil || len(waiting) != one || waiting[none] != "ghcr.io/a/b" {
		t.Fatalf("waiting = %v, err = %v", waiting, err)
	}
	err = scanner.New(server.URL, "other").AnswerPull(t.Context(), imagedata.ScanPullToken{})
	if err == nil || err.Error() != "the scanner answered 401" {
		t.Fatalf("err = %v", err)
	}
	server.Close()
	for _, url := range []string{server.URL, "http://%zz"} {
		if _, err := scanner.New(url, key).Pulls(t.Context()); err == nil {
			t.Fatalf("%s answered", url)
		}
	}
}

func TestURLs(t *testing.T) {
	if got := scanner.URL(); got != "http://telark-discovery-service:8081" {
		t.Fatalf("url = %q", got)
	}
	if got := scanner.LocalURL(); got != "http://localhost:8081" {
		t.Fatalf("local url = %q", got)
	}
}
