package startup

import (
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/telark/telark/services/discovery/internal/startup"
)

const (
	clusterVersion  = "v1.37.0"
	clusterRoute    = "PATCH /api/v1/config/cluster"
	versionedConfig = `{"status":200,"data":{"metadata":{"resourceVersion":"7"}}}`
	wantPatch       = `{"metadata":{"resourceVersion":"7"},"spec":{"cluster":{"version":"` + clusterVersion + `"}}}`
	wantLogged      = "[startup] patched TelarkConfig cluster.version=" + clusterVersion
	refusal         = `{"status":403,"message":"service not allowed on this route"}`
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type infoLog []string

func (l *infoLog) Info(message string) { *l = append(*l, message) }

func answer(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}

// The exporter answers each write the test names in writes, and every read with a versioned config.
func exporter(t *testing.T, status int, body string) *[]string {
	t.Helper()
	var writes []string
	prev := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return answer(http.StatusOK, versionedConfig), nil
		}
		sent, err := io.ReadAll(r.Body)
		if err != nil {
			return nil, err
		}
		writes = append(writes, r.Method+" "+r.URL.Path+" "+strings.TrimSpace(string(sent)))
		return answer(status, body), nil
	})
	t.Cleanup(func() { http.DefaultTransport = prev })
	return &writes
}

// Discovery's token is listed on the cluster route alone, so its one config write goes there and carries nothing else.
func TestReportClusterVersionWritesOnlyTheClusterRoute(t *testing.T) {
	writes := exporter(t, http.StatusOK, versionedConfig)
	var logged infoLog

	if err := startup.ReportClusterVersion(clusterVersion, &logged); err != nil {
		t.Fatalf("ReportClusterVersion() = %v", err)
	}
	if !slices.Equal(*writes, []string{clusterRoute + " " + wantPatch}) {
		t.Fatalf("writes = %q, want one %s %s", *writes, clusterRoute, wantPatch)
	}
	if !slices.Equal(logged, infoLog{wantLogged}) {
		t.Fatalf("logged %q, want %q", logged, wantLogged)
	}
}

func TestReportClusterVersionFailsOnARefusal(t *testing.T) {
	exporter(t, http.StatusForbidden, refusal)
	var logged infoLog

	err := startup.ReportClusterVersion(clusterVersion, &logged)
	if err == nil || !strings.Contains(err.Error(), "failed to patch TelarkConfig cluster.version") ||
		!strings.Contains(err.Error(), "403") {
		t.Fatalf("ReportClusterVersion() = %v, want the refusal with its status", err)
	}
	if logged != nil {
		t.Fatalf("logged %q after a refusal", logged)
	}
}
