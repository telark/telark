package shared

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/base"
	"github.com/telark/telark/internal/rest/clients/shared"
	"github.com/telark/telark/internal/rest/endpoints/reports"
)

const (
	testServiceToken = "test-service-token"
	tokenFileMode    = 0o600
	verbatimBody     = `{"planId":"p","n":1}`
)

// The client reads the token file on each call, as a pod reads the one the kubelet rotates.
func mountServiceToken(t *testing.T, token string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token), tokenFileMode); err != nil {
		t.Fatalf("write the token file: %v", err)
	}
	t.Setenv(dataconstants.EnvServiceTokenFile, file)
	return file
}

func forwardTo(server *httptest.Server) roundTripFunc {
	return func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme = "http"
		r.URL.Host = server.Listener.Addr().String()
		return http.DefaultTransport.RoundTrip(r)
	}
}

func TestCreateJSONPostsBodyVerbatim(t *testing.T) {
	mountServiceToken(t, testServiceToken)
	var gotBody, gotToken, gotContentType, gotMethod string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		gotBody = string(body)
		gotToken = r.Header.Get(dataconstants.HeaderServiceToken)
		gotContentType = r.Header.Get("Content-Type")
		gotMethod = r.Method
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write([]byte(okBody)); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()

	client := shared.New(base.Exporter)
	client.GetHTTPClient().Transport = forwardTo(server)

	resp := client.CreateJSON(reports.CreatePlanReport, json.RawMessage(verbatimBody))
	if resp == nil {
		t.Fatal("expected a response")
	}
	if gotMethod != string(base.Post) {
		t.Fatalf("expected method %q, got %q", base.Post, gotMethod)
	}
	if gotBody != verbatimBody {
		t.Fatalf("expected body %q, got %q", verbatimBody, gotBody)
	}
	if gotToken != testServiceToken {
		t.Fatalf("expected %s %q, got %q", dataconstants.HeaderServiceToken, testServiceToken, gotToken)
	}
	if gotContentType != string(base.JSON) {
		t.Fatalf("expected Content-Type %q, got %q", base.JSON, gotContentType)
	}
}

// Each call sends the token the file holds at that moment, and none once the file is gone.
func TestServiceTokenIsReadOnEachCall(t *testing.T) {
	file := mountServiceToken(t, " first-token\n")
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get(dataconstants.HeaderServiceToken))
		if _, err := w.Write([]byte(okBody)); err != nil {
			t.Errorf("write response: %v", err)
		}
	}))
	defer server.Close()
	client := shared.New(base.Exporter)
	client.GetHTTPClient().Transport = forwardTo(server)

	client.CreateJSON(reports.CreatePlanReport, json.RawMessage(verbatimBody))
	if err := os.WriteFile(file, []byte("second-token"), tokenFileMode); err != nil {
		t.Fatalf("rotate the token file: %v", err)
	}
	client.CreateJSON(reports.CreatePlanReport, json.RawMessage(verbatimBody))
	if err := os.Remove(file); err != nil {
		t.Fatalf("remove the token file: %v", err)
	}
	client.CreateJSON(reports.CreatePlanReport, json.RawMessage(verbatimBody))

	if want := []string{"first-token", "second-token", ""}; !slices.Equal(seen, want) {
		t.Fatalf("tokens sent = %q, want %q", seen, want)
	}
	if got := shared.ServiceToken(); got != "" {
		t.Fatalf("ServiceToken without a file = %q, want none", got)
	}
}
