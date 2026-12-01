package response

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
)

const (
	cause      = "spec field not found"
	unmarshal  = "error while unmarshaling resource to JSON"
	causeSep   = ": "
	causeCount = 1
)

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	original := os.Stdout
	os.Stdout = writer
	fn()
	os.Stdout = original
	if err := writer.Close(); err != nil {
		t.Fatalf("close pipe: %v", err)
	}
	out, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read pipe: %v", err)
	}
	return string(out)
}

func send(message string, err error) {
	responseutils.LogAndSendResponse(httptest.NewRecorder(), http.StatusInternalServerError, response.OperationError, message, nil, err)
}

// The exporter's warning and debug lines go through WithCause as well.
func TestWithCauseNamesTheCauseOnce(t *testing.T) {
	full := unmarshal + causeSep + cause
	for _, message := range []string{full, unmarshal} {
		if got := responseutils.WithCause(message, errors.New(cause)); got != full {
			t.Errorf("WithCause(%q) = %q, want %q", message, got, full)
		}
	}
}

// A message built around its cause logs it once; a bare one gets it appended.
func TestLogAndSendResponseLogsTheCauseOnce(t *testing.T) {
	full := unmarshal + causeSep + cause
	for _, message := range []string{full, unmarshal} {
		logged := captureStdout(t, func() { send(message, errors.New(cause)) })
		if !strings.Contains(logged, full) || strings.Count(logged, cause) != causeCount {
			t.Errorf("message %q logged %q, want %q once", message, logged, full)
		}
	}
	if logged := captureStdout(t, func() { send(full, nil) }); logged != "" {
		t.Errorf("an answer without an error logged %q", logged)
	}
}
