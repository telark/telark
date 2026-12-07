package logs

import (
	"fmt"
	"testing"

	"github.com/telark/telark/services/exporter/internal/constants"
)

const (
	requestName = "enroll-1"
	accountID   = "user-1"
	generation  = 2
	// What a telark-auth holder controls: a newline in either would start a log line of its own.
	forgedEmail     = "test@example.com\n2026/01/01 00:00:00 [INFO] forged"
	forgedRequester = "ops\n[INFO] forged"
	quotedEmail     = `"test@example.com\n2026/01/01 00:00:00 [INFO] forged"`
	quotedRequester = `"ops\n[INFO] forged"`
)

// An AuthRequest's email and requestedBy are written by whoever may create one, so the exporter's lines quote them.
func TestAuthRequestLinesQuoteWhatTheRequesterWrote(t *testing.T) {
	lines := map[string]struct{ got, want string }{
		"status": {
			fmt.Sprintf(string(constants.InfAuthRequestStatus), requestName, forgedEmail, forgedRequester, "approved"),
			"auth request enroll-1 for " + quotedEmail + ", by " + quotedRequester + ": approved",
		},
		"bootstrap request": {
			fmt.Sprintf(string(constants.InfBootstrapRequest), requestName, "recover", forgedRequester, "opened", "an auth request"),
			"auth request enroll-1 (recover, opened by " + quotedRequester + "): opened, cause: an auth request",
		},
		"bootstrap reset": {
			fmt.Sprintf(string(constants.InfBootstrapReset), accountID, requestName, forgedRequester, generation),
			"reset the bootstrap account user-1 for auth request enroll-1, created by " + quotedRequester +
				": its passkeys, sessions and anchor are gone, generation 2",
		},
	}
	for name, line := range lines {
		t.Run(name, func(t *testing.T) {
			if line.got != line.want {
				t.Fatalf("line = %q, want %q", line.got, line.want)
			}
		})
	}
}
