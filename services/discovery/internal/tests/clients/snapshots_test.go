package clients

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/telark/telark/services/discovery/internal/clients"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/tests/testutil"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func exporterAnswers(t *testing.T, status int, body string) *int {
	t.Helper()
	calls := new(int)
	prev := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		*calls++
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = prev })
	return calls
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
			synctest.Test(t, func(t *testing.T) {
				resetExporter(t)
				calls := exporterAnswers(t, http.StatusOK, tc.body)
				start := time.Now()
				_, err := clients.NewSnapshotClient().CreateSnapshotAndReturnPath("id", "scope", "ns", constants.DefaultAddValue, nil)
				if err == nil || err.Error() != tc.want {
					t.Fatalf("CreateSnapshotAndReturnPath = %v, want %q", err, tc.want)
				}
				testutil.Equal(t, "attempts", *calls, constants.SnapshotWriteMaxAttempts)
				testutil.Equal(t, "wait between attempts", time.Since(start),
					(constants.SnapshotWriteMaxAttempts-constants.DefaultAddValue)*constants.SnapshotWriteRetryIntervalSec*time.Second)
			})
		})
	}
}
