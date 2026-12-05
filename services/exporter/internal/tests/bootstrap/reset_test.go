package bootstrap

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/data/resources/authrequest"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	"github.com/telark/telark/internal/rest/base"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/internal/rest/router"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	resetPath   = basePath + "/reset"
	statusLabel = "status"
	resetBody   = `{"authRequest":"%s"}`
	unknownMail = "nobody@example.com"
	boundKey    = "cred-bound"
	syncedKey   = "cred-synced"
	otherKey    = "cred-other"
)

// An AuthRequest as telark auth reset creates it: the admission policy admitted its spec.reset.
func askReset(t *testing.T, email, phase string) string {
	t.Helper()
	return ask(t, authrequest.Spec{Email: email, RequestedBy: requester, Reset: true}, phase)
}

// The pinned account with two anchored passkeys it signs in with and a session, beside another Admin's passkey; alerts
// are off, so only a notice sent whatever the switch says reaches that Admin.
func resettable(t *testing.T, status *telarkconfig.BootstrapStatus) *dynamicfake.FakeDynamicClient {
	t.Helper()
	withNotices(t)
	if status.Pinned() {
		status.Passkeys = []telarkconfig.BootstrapPasskey{{CredentialID: boundKey}, {CredentialID: syncedKey}}
	}
	owner := withIdentities(t, active(pinnedID, pinnedEmail, true, adminRoleID).seed(t), boundKey, syncedKey)
	return installFake(t, append(directory(t), alertsOff(t, configWith(t, status)), owner,
		anchorable(t, pinnedID, boundKey, false), anchorable(t, pinnedID, syncedKey, true), session(t, pinnedID),
		anchorable(t, adminID, otherKey, false))...)
}

func reset(t *testing.T, name string) (status int, reason string) {
	t.Helper()
	w := serveAs(t, internal, http.MethodPost, resetPath, fmt.Sprintf(resetBody, name))
	return w.Code, message(t, w)
}

// A reset waits for nothing: the pinned account's passkeys, passkey sign-ins and sessions go, the anchor empties, a
// freeze in force ends and the generation moves, so what began before is refused and the next passkey is the anchor.
func TestResetLeavesThePinnedAccountNoWayIn(t *testing.T) {
	client := resettable(t, pinned(pending(time.Now().Add(-time.Hour))))
	frozen := freezeCall(t, http.MethodPost, freezeBody).Generation

	status, reason := reset(t, askReset(t, pinnedEmail, constants.EmptyString))

	equal(t, statusLabel, status, http.StatusOK)
	equal(t, "message", reason, string(constants.MsgBootstrapReset))
	stored := storedStatus(t, client)
	equal(t, anchoredLabel, len(stored.Passkeys), none)
	equal(t, generationLabel, stored.Generation, frozen+one)
	equal(t, "frozen", stored.Frozen(time.Now()), false)
	equal(t, pinnedLabel, stored.UserID, pinnedID)
	equal(t, "the open request stays", stored.Newest().Open(), true)
	equal(t, "its passkey sign-ins", len(storedUser(t, client, pinnedID).Identities), none)
	for name, kept := range map[string]bool{boundKey: false, syncedKey: false, otherKey: true} {
		equal(t, name+" stored", passkeyStored(t, client, name), kept)
	}
	equal(t, "sessions left", countOf(t, client, v1alpha1.SessionMetadata), none)

	writesAnswer(t, "begun before the reset", pinnedID, stampOf(frozen), http.StatusConflict, string(constants.ErrBootstrapStale))
	w := write(t, fencedWrites()["passkey"], pinnedID, stampOf(stored.Generation))
	equal(t, "the link's passkey", w.Code, http.StatusOK)
	equal(t, "anchored after the link", len(storedStatus(t, client).Passkeys), one)
}

// Every active Admin on ALL hears of a reset even with the alerts off, and reads who asked for it.
func TestResetTellsEveryAdmin(t *testing.T) {
	resettable(t, pinned())
	status, _ := reset(t, askReset(t, pinnedEmail, authrequest.PhasePending))
	equal(t, statusLabel, status, http.StatusOK)
	want := fmt.Sprintf(constants.NotifBootstrapResetMessage, requester)
	for _, id := range []string{pinnedID, adminID} {
		got := notices(t, id)
		if len(got) != one {
			t.Fatalf("%s got %d notices, want 1", id, len(got))
		}
		equal(t, id+" title", got[none].Title, constants.NotifBootstrapResetTitle)
		equal(t, id+" message", got[none].Message, want)
		equal(t, id+" metadata", len(got[none].Metadata), none)
	}
	equal(t, "a reader's notices", len(notices(t, readerID)), none)
}

// The exporter reads the AuthRequest back itself: only one the policy admitted as a reset, for the pinned account, that
// no run started, resets it. Auth's word, or an enrollment's object, changes nothing.
func TestResetRefusesWhatThePolicyDidNotAdmit(t *testing.T) {
	notReset := string(constants.ErrBootstrapNotReset)
	cases := []struct {
		name   string
		status *telarkconfig.BootstrapStatus
		ask    func(t *testing.T) string
		want   int
		reason string
	}{
		{"no name", pinned(), func(*testing.T) string { return constants.EmptyString },
			http.StatusBadRequest, string(constants.ErrBootstrapAuthRequestName)},
		{"no such object", pinned(), func(*testing.T) string { return missingName },
			http.StatusNotFound, string(constants.ErrAuthRequestNotFound)},
		{"an enrollment's object", pinned(), func(t *testing.T) string { return askFor(t, pinnedEmail, constants.EmptyString) },
			http.StatusConflict, notReset},
		{"another account's email", pinned(), func(t *testing.T) string { return askReset(t, otherEmail, constants.EmptyString) },
			http.StatusConflict, notReset},
		{"nobody's email", pinned(), func(t *testing.T) string { return askReset(t, unknownMail, constants.EmptyString) },
			http.StatusConflict, notReset},
		{"already run", pinned(), func(t *testing.T) string { return askReset(t, pinnedEmail, authrequest.PhaseLinkReady) },
			http.StatusConflict, notReset},
		{"completed", pinned(), func(t *testing.T) string { return askReset(t, pinnedEmail, authrequest.PhaseCompleted) },
			http.StatusConflict, notReset},
		{"not pinned", &telarkconfig.BootstrapStatus{}, func(t *testing.T) string { return askReset(t, pinnedEmail, constants.EmptyString) },
			http.StatusConflict, string(constants.ErrBootstrapNotPinned)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := resettable(t, c.status)
			create(t, client, active(otherID, otherEmail, false).seed(t))
			status, reason := reset(t, c.ask(t))
			equal(t, statusLabel, status, c.want)
			equal(t, "reason", reason, c.reason)
			unchanged(t, client, len(c.status.Passkeys))
			equal(t, "notices", len(notices(t, adminID)), none)
		})
	}
}

// The exporter marks the AuthRequest before the first delete, so one object resets once: auth reports the phase, and
// an auth that never reports it can't replay the request against the passkey enrolled since.
func TestResetRunsOncePerAuthRequest(t *testing.T) {
	client := resettable(t, pinned())
	asked := askReset(t, pinnedEmail, constants.EmptyString)
	status, _ := reset(t, asked)
	equal(t, statusLabel, status, http.StatusOK)
	mark := resetMark(t, client, asked)
	if _, err := time.Parse(time.RFC3339, mark); err != nil {
		t.Fatalf("status.resetAt = %q, want an RFC 3339 time", mark)
	}
	w := write(t, fencedWrites()["passkey"], pinnedID, stampOf(storedStatus(t, client).Generation))
	equal(t, "the link's passkey", w.Code, http.StatusOK)

	status, reason := reset(t, asked)

	equal(t, "replay status", status, http.StatusConflict)
	equal(t, "replay reason", reason, string(constants.ErrBootstrapNotReset))
	stored := storedStatus(t, client)
	equal(t, anchoredLabel, len(stored.Passkeys), one)
	equal(t, generationLabel, stored.Generation, int64(one))
	equal(t, "the mark", resetMark(t, client, asked), mark)
	equal(t, "notices", len(notices(t, adminID)), one)
}

// An AuthRequest CRD from before the mark drops it and still answers 200: nothing resets without it.
func TestResetNeedsItsMarkStored(t *testing.T) {
	client := resettable(t, pinned())
	asked := askReset(t, pinnedEmail, constants.EmptyString)
	client.PrependReactor(verbPatch, v1alpha1.AuthRequestMetadata.Plural, func(k8stesting.Action) (bool, runtime.Object, error) {
		stored, err := client.Tracker().Get(gvrOf(v1alpha1.AuthRequestMetadata), v1alpha1.AuthRequestMetadata.Namespace, asked)
		return true, stored, err
	})
	status, reason := reset(t, asked)
	equal(t, statusLabel, status, http.StatusInternalServerError)
	equal(t, "reason", reason, fmt.Sprintf(string(constants.ErrAuthRequestStatusPruned), asked))
	unchanged(t, client, two)
	equal(t, "notices", len(notices(t, adminID)), none)
}

func resetMark(t *testing.T, client *dynamicfake.FakeDynamicClient, name string) string {
	t.Helper()
	stored, err := client.Tracker().Get(gvrOf(v1alpha1.AuthRequestMetadata), v1alpha1.AuthRequestMetadata.Namespace, name)
	if err != nil {
		t.Fatal(err)
	}
	mark, _, _ := unstructured.NestedString(stored.(*unstructured.Unstructured).Object, constants.FieldStatus, authrequest.FieldResetAt)
	return mark
}

func unchanged(t *testing.T, client *dynamicfake.FakeDynamicClient, anchored int) {
	t.Helper()
	stored := storedStatus(t, client)
	equal(t, anchoredLabel, len(stored.Passkeys), anchored)
	equal(t, generationLabel, stored.Generation, int64(none))
	equal(t, "passkeys stored", passkeyStored(t, client, boundKey) && passkeyStored(t, client, syncedKey), true)
	equal(t, "sessions left", countOf(t, client, v1alpha1.SessionMetadata), one)
}

// Only a peer reaches the route, and the capability map lists auth alone for it: no session resets, the bootstrap
// account's included.
func TestResetRouteIsInternal(t *testing.T) {
	key := router.Key(base.Post, bootstrapeps.ResetAccount)
	equal(t, "requirement", authz.Requirements()[key].Access, xauthz.AccessInternal)
	equal(t, "callers", slices.Equal(authz.Callers()[key], []string{dataconstants.ServiceAuth}), true)
	client := resettable(t, pinned())
	equal(t, "not JSON", serveAs(t, internal, http.MethodPost, resetPath, notJSON).Code, http.StatusUnprocessableEntity)
	unchanged(t, client, two)
}

// A reset that can't finish says so and leaves the anchor and the generation alone: the anchor empties only once the
// passkeys are gone, and auth seals no link on a failure. One that failed after its mark is spent: the owner asks again.
func TestResetReportsWhatFailed(t *testing.T) {
	cases := map[string]struct {
		verb, resource string
		retry          int
	}{
		"reading the account":  {verbList, v1alpha1.UserMetadata.Plural, http.StatusOK},
		"reading the status":   {verbGet, v1alpha1.TelarkConfigMetadata.Plural, http.StatusOK},
		"writing the mark":     {verbPatch, v1alpha1.AuthRequestMetadata.Plural, http.StatusOK},
		"deleting the session": {verbDelete, v1alpha1.SessionMetadata.Plural, http.StatusConflict},
		"deleting the passkey": {verbDelete, v1alpha1.PasskeyMetadata.Plural, http.StatusConflict},
		"writing the status":   {verbPatch, v1alpha1.TelarkConfigMetadata.Plural, http.StatusConflict},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client := resettable(t, pinned())
			asked := askReset(t, pinnedEmail, constants.EmptyString)
			failing(client, c.verb, c.resource)
			status, _ := reset(t, asked)
			equal(t, statusLabel, status, http.StatusInternalServerError)
			client.ReactionChain = client.ReactionChain[one:]
			stored := storedStatus(t, client)
			equal(t, anchoredLabel, len(stored.Passkeys), two)
			equal(t, generationLabel, stored.Generation, int64(none))
			equal(t, "notices", len(notices(t, adminID)), none)
			writesAnswer(t, "nothing was fenced off", adminID, authdata.Stamp{}, http.StatusOK, constants.EmptyString)
			status, _ = reset(t, asked)
			equal(t, "retry", status, c.retry)
		})
	}
}
