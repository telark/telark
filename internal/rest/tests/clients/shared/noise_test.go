package shared

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/telark/telark/internal/rest/clients/auth/session"
	"github.com/telark/telark/internal/rest/clients/notifications"
	restconstants "github.com/telark/telark/internal/rest/constants"
	authendpoints "github.com/telark/telark/internal/rest/endpoints/auth"
)

const (
	peerBody         = `{"status":500,"message":"peer-body-must-not-be-logged"}`
	clientErrBody    = `{"status":400,"message":"field x is invalid"}`
	okBody           = `{"status":200,"operation":"Success"}`
	levelDebug       = "[DEBUG]"
	levelWarning     = "[WARNING]"
	levelError       = "[ERROR]"
	statusField      = "status=%d"
	methodField      = "method=%s"
	wantSilent       = "a successful call must log nothing, got: %q"
	wantOneLine      = "one failure must produce exactly one log line, got %d: %q"
	wantField        = "log line lost %q, a failure is no longer diagnosable: %s"
	wantNoBody       = "the peer response body reached the log: %s"
	wantNotInMessage = "a 5xx peer body must not reach the caller, got %q"
	wantLevel        = "expected level %s for this outcome, got: %s"
	unwantedLevels   = "expected no %s for a routine %d, got: %s"
	singleLogLine    = 1
)

func respondWith(status int, body string) roundTripFunc {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: status,
			Body:       io.NopCloser(strings.NewReader(body)),
			Header:     http.Header{},
		}, nil
	}
}

func logLines(out string) []string {
	trimmed := strings.TrimSpace(out)
	if trimmed == emptyBody {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func TestSuccessfulCallLogsNothing(t *testing.T) {
	client := session.NewClient()
	client.GetHTTPClient().Transport = respondWith(http.StatusOK, okBody)

	logged := captureStdout(t, func() {
		client.DeleteSessionByToken(secretToken)
	})

	if strings.TrimSpace(logged) != emptyBody {
		t.Errorf(wantSilent, logged)
	}
}

func TestServerErrorLogsOnceAndKeepsTheBodyOutOfLogAndMessage(t *testing.T) {
	client := session.NewClient()
	client.GetHTTPClient().Transport = respondWith(http.StatusInternalServerError, peerBody)

	var message string
	logged := captureStdout(t, func() {
		message = client.DeleteSessionByToken(secretToken).Message
	})

	lines := logLines(logged)
	if len(lines) != singleLogLine {
		t.Fatalf(wantOneLine, len(lines), logged)
	}
	for _, want := range []string{
		string(authendpoints.DeleteSelfSession),
		fmt.Sprintf(statusField, http.StatusInternalServerError),
		fmt.Sprintf(methodField, http.MethodDelete),
	} {
		if !strings.Contains(logged, want) {
			t.Errorf(wantField, want, logged)
		}
	}
	if strings.Contains(logged, peerBody) {
		t.Errorf(wantNoBody, logged)
	}
	if strings.Contains(message, peerBody) {
		t.Errorf(wantNotInMessage, message)
	}
}

func TestRoutineNotFoundIsNotWarnOrError(t *testing.T) {
	client := session.NewClient()
	client.GetHTTPClient().Transport = roundTripFunc(notFound)

	logged := captureStdout(t, func() {
		if _, err := client.GetSessionByToken(secretToken); err == nil {
			t.Error("expected a failure from the session lookup")
		}
	})

	for _, level := range []string{levelWarning, levelError} {
		if strings.Contains(logged, level) {
			t.Errorf(unwantedLevels, level, http.StatusNotFound, logged)
		}
	}
	if !strings.Contains(logged, levelDebug) {
		t.Errorf(wantLevel, levelDebug, logged)
	}
}

func TestTransportFailureStaysAtWarn(t *testing.T) {
	client := notifications.NewClient()
	client.GetHTTPClient().Transport = roundTripFunc(transportError)

	logged := captureStdout(t, func() {
		if _, err := client.List(context.Background(), secretUserID, notifications.ListOptions{}); err == nil {
			t.Error("expected a failure from the notification list call")
		}
	})

	if len(logLines(logged)) != singleLogLine {
		t.Fatalf(wantOneLine, len(logLines(logged)), logged)
	}
	if !strings.Contains(logged, levelWarning) {
		t.Errorf(wantLevel, levelWarning, logged)
	}
}

func TestClientErrorKeepsThePeerMessage(t *testing.T) {
	client := session.NewClient()
	client.GetHTTPClient().Transport = respondWith(http.StatusBadRequest, clientErrBody)

	message := client.DeleteSessionByToken(secretToken).Message
	if !strings.Contains(message, clientErrBody) {
		t.Errorf("a 4xx peer message must reach the caller, got %q", message)
	}
}

// A failed read follows the same rule as a refused write: a 4xx keeps the peer's words, a 5xx's body stays out.
func TestFailedReadKeepsOnlyAClientErrorBody(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"a refusal":    {http.StatusBadRequest, clientErrBody, "HTTP 400: " + clientErrBody},
		"a peer fault": {http.StatusInternalServerError, peerBody, "HTTP 500: upstream service error"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := sessionWith(respondWith(c.status, c.body)).GetSessionByToken(secretToken)
			if err == nil || err.Error() != c.want {
				t.Errorf("error = %v, want %q", err, c.want)
			}
		})
	}
}

// A refusal's body can reach a log line, a response or a CR status, so both paths cut it short and drop control characters.
func TestRefusedCallBoundsThePeerBody(t *testing.T) {
	const (
		prefix   = "HTTP 400: "
		twoBytes = "é"
		limit    = restconstants.PeerErrorMessageLimit
	)
	cases := map[string]struct{ body, want string }{
		"control characters": {"field\x00 x\r\n\x1b[31m is invalid\n", prefix + "field x[31m is invalid"},
		"an oversize body":   {"x" + strings.Repeat(twoBytes, limit), prefix + "x" + strings.Repeat(twoBytes, (limit-len("x"))/len(twoBytes))},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client := sessionWith(respondWith(http.StatusBadRequest, c.body))
			if _, err := client.GetSessionByToken(secretToken); err == nil || err.Error() != c.want {
				t.Errorf("read error = %.80q, want %.80q", err, c.want)
			}
			if message := client.DeleteSessionByToken(secretToken).Message; message != c.want {
				t.Errorf("write message = %.80q, want %.80q", message, c.want)
			}
		})
	}
}
