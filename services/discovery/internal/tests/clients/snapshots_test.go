package clients

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func exporterAnswers(t *testing.T, body string) {
	t.Helper()
	prev := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = prev })
}

func TestCreateSnapshotNamesWhatTheAnswerLacks(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"data that is not an object": {
			body: `{"status":200,"operation":"Success","data":"x"}`,
			want: "failed to get snapshot data map: the response data is not an object",
		},
		"an object without a path": {
			body: `{"status":200,"operation":"Success","data":{}}`,
			want: "failed to get snapshot path: the response data has no path",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv(constants.EnvSnapshotWriteMaxAttempts, "1")
			resetExporter(t)
			exporterAnswers(t, tc.body)
			_, err := clients.NewSnapshotClient().CreateSnapshotAndReturnPath("id", "scope", "ns", constants.DefaultAddValue, nil)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("CreateSnapshotAndReturnPath = %v, want %q", err, tc.want)
			}
		})
	}
}
