package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/telark/telark/internal/data/resources/authrequest"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	dynamicfake "k8s.io/client-go/dynamic/fake"
)

const (
	emailOnlyBody     = `{"email":"admin@example.com"}`
	noAuthRequestBody = `{"email":"admin@example.com","authRequest":""}`
	missingName       = "enroll-missing"
	authRequests      = "authrequests"
)

func message(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var envelope struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Message
}

// A request opens only from the AuthRequest a run serves: without its name nothing opens, through the route or the
// package.
func TestOpenNeedsAnAuthRequest(t *testing.T) {
	client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t))...)
	for name, body := range map[string]string{"no authRequest": emailOnlyBody, "an empty authRequest": noAuthRequestBody} {
		w := serveAs(t, internal, http.MethodPost, requestsPath, body)
		equal(t, name+" status", w.Code, http.StatusBadRequest)
		equal(t, name+" message", message(t, w), string(constants.ErrBootstrapAuthRequestName))
	}
	outcome, err := bootstrap.Open(newOptimizer(t), pinnedEmail, constants.EmptyString)
	if !errors.Is(err, bootstrap.ErrAuthRequestName) || outcome.Result.Request.ID != constants.EmptyString || len(outcome.Changed) != none {
		t.Fatalf("open = %+v, %v, want the auth request refusal and no outcome", outcome, err)
	}
	equal(t, "requests", len(storedStatus(t, client).Requests), none)
}

// The exporter reads the AuthRequest back from the API server: one that doesn't exist, names another email or that a
// run already started opens nothing, so a compromised auth can't open a recovery nobody asked for.
func TestOpenRefusesAnAuthRequestThatDoesNotMatch(t *testing.T) {
	off := string(constants.ErrBootstrapAuthRequestOff)
	cases := []struct {
		name string
		ask  func(t *testing.T, client *dynamicfake.FakeDynamicClient) (string, string)
		want int
	}{
		{"missing", func(*testing.T, *dynamicfake.FakeDynamicClient) (string, string) {
			return missingName, string(constants.ErrAuthRequestNotFound)
		}, http.StatusNotFound},
		{"for another email", func(t *testing.T, _ *dynamicfake.FakeDynamicClient) (string, string) {
			return askFor(t, otherEmail, constants.EmptyString), off
		}, http.StatusConflict},
		{"waiting for its approval", func(t *testing.T, _ *dynamicfake.FakeDynamicClient) (string, string) {
			return askFor(t, pinnedEmail, authrequest.PhaseWaitingForApproval), off
		}, http.StatusConflict},
		{"left halfway", func(t *testing.T, _ *dynamicfake.FakeDynamicClient) (string, string) {
			return askFor(t, pinnedEmail, authrequest.PhaseRecovering), off
		}, http.StatusConflict},
		{"completed", func(t *testing.T, _ *dynamicfake.FakeDynamicClient) (string, string) {
			return askFor(t, pinnedEmail, authrequest.PhaseCompleted), off
		}, http.StatusConflict},
		{"unreadable", func(t *testing.T, client *dynamicfake.FakeDynamicClient) (string, string) {
			name := askFor(t, pinnedEmail, constants.EmptyString)
			failing(client, verbGet, authRequests)
			return name, fmt.Errorf(string(constants.ErrAuthRequestRead), name, errDown).Error()
		}, http.StatusInternalServerError},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t))...)
			name, want := c.ask(t, client)
			w := serveAs(t, internal, http.MethodPost, requestsPath, fmt.Sprintf(openBody, pinnedEmail, name))
			equal(t, "status", w.Code, c.want)
			equal(t, "message", message(t, w), want)
			equal(t, "requests", len(storedStatus(t, client).Requests), none)
		})
	}
}

// A run reads its AuthRequest before it reports any phase, so one still Pending opens, and the email matches whatever
// its case.
func TestOpenTakesTheAuthRequestARunServes(t *testing.T) {
	for name, ask := range map[string]func(t *testing.T) string{
		"pending":               func(t *testing.T) string { return askFor(t, pinnedEmail, authrequest.PhasePending) },
		"the email in capitals": func(t *testing.T) string { return askFor(t, strings.ToUpper(pinnedEmail), constants.EmptyString) },
	} {
		t.Run(name, func(t *testing.T) {
			installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t))...)
			opened := call(t, requestsPath, fmt.Sprintf(openBody, pinnedEmail, ask(t)), http.StatusOK)
			equal(t, "requester", opened.Request.RequestedBy, requester)
		})
	}
}

// The requester is the AuthRequest's creator, stored on the request, answered with it, and named first in every opened
// notice: the pinned account reads who a replacement names, another Admin on ALL reads that masked.
func TestOpenedRequestNamesItsRequester(t *testing.T) {
	hours := bootstrap.WaitHours()
	rule := fmt.Sprintf(constants.NotifBootstrapOpenedRule, hours)
	recoverText := fmt.Sprintf(constants.NotifBootstrapOpenedRecover, requester, hours)
	cases := []struct {
		name  string
		email string
		texts map[string]string
	}{
		{"recover", pinnedEmail, map[string]string{pinnedID: recoverText, adminID: recoverText}},
		{"replace", otherEmail, map[string]string{
			pinnedID: fmt.Sprintf(constants.NotifBootstrapOpenedReplace, requester, otherEmail) + rule,
			adminID:  fmt.Sprintf(constants.NotifBootstrapOpenedMasked, requester) + rule,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withNotices(t)
			client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true, adminRoleID).seed(t))...)

			opened := open(t, c.email, http.StatusOK)

			equal(t, "answered requester", opened.Request.RequestedBy, requester)
			equal(t, "stored requester", storedStatus(t, client).Requests[none].RequestedBy, requester)
			for id, want := range c.texts {
				got := notices(t, id)
				if len(got) != one {
					t.Fatalf("%s got %d notices, want 1", id, len(got))
				}
				equal(t, id+" title", got[none].Title, constants.NotifBootstrapOpenedTitle)
				equal(t, id+" message", got[none].Message, want)
				equal(t, id+" reads the requester first", strings.HasPrefix(got[none].Message, requester+" opened an auth request"), true)
			}
		})
	}
}
