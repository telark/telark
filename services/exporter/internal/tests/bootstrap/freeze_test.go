package bootstrap

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	freezePath     = basePath + "/freeze"
	sessionsPath   = "/api/v1/internal/auth/users/%s/sessions"
	freezeBody     = `{"requestId":"` + requestID + `"}`
	noRequestBody  = `{"requestId":""}`
	generationBody = `{"generation":%d}`
	linkBody       = `{"generation":%d,"linkDigest":"%s","windowSeconds":%d}`
	passkeyBody    = `{"credentialId":"%s","publicKey":"AQID","deviceName":"laptop","deviceType":"platform","creationTimestamp":"%s"}`
	sessionBody    = `{"sessionToken":"%s","createdTimestamp":"%s","expiresTimestamp":"%s"}`
	identitiesBody = `{"identities":[{"provider":"passkey","subject":"%s"}]}`
	linkDigest     = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	otherDigest    = "60303ae22b998861bce3b28f33eec1be758a213c86c93c076dbe9f558c11c752"
	linkWindow     = 600
	verbCreate     = "create"
	firstStamp     = "0"
	// Long enough for a freeze that didn't wait for the write in flight to return.
	freezeWait      = 200 * time.Millisecond
	flightDeadline  = 10 * time.Second
	generationLabel = "generation"
	anchoredLabel   = "anchored"
	pinnedLabel     = "pinned"
	requestLabel    = "request"
	sessionTTL      = time.Hour
)

// The three writes the fence covers, each new at every call: a passkey, a session and a passkey identity.
func fencedWrites() map[string]func(t *testing.T, userID string) *http.Request {
	unique := func() string { return strconv.FormatInt(time.Now().UnixNano(), base36) }
	request := func(t *testing.T, method, path, body string) *http.Request {
		return httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	}
	return map[string]func(t *testing.T, userID string) *http.Request{
		"passkey": func(t *testing.T, userID string) *http.Request {
			r := request(t, http.MethodPost, passkeysPath, fmt.Sprintf(passkeyBody, "cred-"+unique(), stamp(time.Now())))
			r.Header.Set(constants.HeaderUserID, userID)
			return r
		},
		"session": func(t *testing.T, userID string) *http.Request {
			now := time.Now()
			return request(t, http.MethodPost, fmt.Sprintf(sessionsPath, userID),
				fmt.Sprintf(sessionBody, "token-"+unique(), stamp(now), stamp(now.Add(sessionTTL))))
		},
		"identity": func(t *testing.T, userID string) *http.Request {
			return request(t, http.MethodPatch, usersPath+pathSep+userID, fmt.Sprintf(identitiesBody, "cred-"+unique()))
		},
	}
}

// Sends one fenced write as auth does, with the stamp of the ceremony it ends.
func write(t *testing.T, build func(*testing.T, string) *http.Request, userID string, stamped authdata.Stamp) *httptest.ResponseRecorder {
	t.Helper()
	r := build(t, userID)
	for header, value := range stamped.Headers() {
		r.Header.Set(header, value)
	}
	return serve(t, r.WithContext(xauthz.WithIdentity(r.Context(), internal)))
}

// Every fenced write on userID answers want, and a refusal carries reason.
func writesAnswer(t *testing.T, name, userID string, stamped authdata.Stamp, want int, reason string) {
	t.Helper()
	for kind, build := range fencedWrites() {
		w := write(t, build, userID, stamped)
		equal(t, name+": "+kind, w.Code, want)
		if reason != constants.EmptyString {
			equal(t, name+": "+kind+" reason", message(t, w), reason)
		}
	}
}

// Past the fence, the pinned account's identity is written. Its session carries no proof here, so the anchor refuses
// it, and its passkey answers passkeyWant: an empty anchor takes it, and one that holds a passkey asks for a co-sign.
func writesPassTheFence(t *testing.T, name string, stamped authdata.Stamp, passkeyWant int) {
	t.Helper()
	want := map[string]int{"passkey": passkeyWant, "session": http.StatusForbidden, "identity": http.StatusOK}
	reasons := map[int]string{http.StatusOK: constants.EmptyString, http.StatusConflict: string(constants.ErrBootstrapUnsigned),
		http.StatusForbidden: string(constants.ErrBootstrapSessionProof)}
	for kind, build := range fencedWrites() {
		w := write(t, build, pinnedID, stamped)
		equal(t, name+": "+kind, w.Code, want[kind])
		if w.Code != http.StatusOK {
			equal(t, name+": "+kind+" reason", message(t, w), reasons[w.Code])
		}
	}
}

// A freeze call the exporter takes, and the freeze it answers with.
func freezeCall(t *testing.T, method, body string) bootstrapeps.FreezeResult {
	t.Helper()
	w := serveAs(t, internal, method, freezePath, body)
	if w.Code != http.StatusOK {
		t.Fatalf("%s %s = %d %s", method, freezePath, w.Code, w.Body.String())
	}
	var envelope struct {
		Data bootstrapeps.FreezeResult `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}

func frozenAccount(t *testing.T) (client *dynamicfake.FakeDynamicClient, generation int64) {
	t.Helper()
	client, _, _ = recoveryAccount(t)
	return client, freezeCall(t, http.MethodPost, freezeBody).Generation
}

func stampOf(generation int64) authdata.Stamp {
	return authdata.Stamp{Generation: strconv.FormatInt(generation, constants.DecimalBase)}
}

// A freeze raises the generation, so a write stamped before it is refused while the account is frozen and for good
// after the thaw. The freeze's own generation writes nothing either until the thaw.
func TestFreezeRefusesEveryEarlierStamp(t *testing.T) {
	stale, frozen := string(constants.ErrBootstrapStale), string(constants.ErrBootstrapFrozen)
	client, _, _ := recoveryAccount(t)
	before := authdata.Stamp{Generation: firstStamp}
	writesPassTheFence(t, "before the freeze", before, http.StatusOK)

	froze := freezeCall(t, http.MethodPost, freezeBody)
	equal(t, generationLabel, froze.Generation, int64(one))
	stored := storedStatus(t, client)
	equal(t, "stored generation", stored.Generation, froze.Generation)
	equal(t, "freeze names its request", stored.Freeze.RequestID, requestID)
	equal(t, "frozen", stored.Frozen(time.Now()), true)
	writesAnswer(t, "stale while frozen", pinnedID, before, http.StatusConflict, stale)
	writesAnswer(t, "current while frozen", pinnedID, stampOf(froze.Generation), http.StatusConflict, frozen)
	writesAnswer(t, "another account", adminID, authdata.Stamp{}, http.StatusOK, constants.EmptyString)

	freezeCall(t, http.MethodDelete, fmt.Sprintf(generationBody, froze.Generation))
	equal(t, "thawed", storedStatus(t, client).Frozen(time.Now()), false)
	writesAnswer(t, "stale after the thaw", pinnedID, before, http.StatusConflict, stale)
	writesPassTheFence(t, "current after the thaw", stampOf(froze.Generation), http.StatusConflict)
}

// While a recovery waits for its link, only the registration that link opened passes, and only under the freeze's
// generation.
func TestLinkRegistrationPassesTheFreeze(t *testing.T) {
	frozen := string(constants.ErrBootstrapFrozen)
	client, generation := frozenAccount(t)
	handed := freezeCall(t, http.MethodPatch, fmt.Sprintf(linkBody, generation, linkDigest, linkWindow))
	equal(t, "generation kept", handed.Generation, generation)
	equal(t, "digest stored", storedStatus(t, client).Freeze.LinkDigest, linkDigest)

	link := stampOf(generation)
	link.Link = linkDigest
	writesPassTheFence(t, "the link's registration", link, http.StatusOK)
	other := stampOf(generation)
	other.Link = otherDigest
	writesAnswer(t, "another link", pinnedID, other, http.StatusConflict, frozen)
	writesAnswer(t, "no link", pinnedID, stampOf(generation), http.StatusConflict, frozen)
	earlier := authdata.Stamp{Generation: firstStamp, Link: linkDigest}
	writesAnswer(t, "the link under an earlier generation", pinnedID, earlier, http.StatusConflict, string(constants.ErrBootstrapStale))

	again := freezeCall(t, http.MethodPost, freezeBody).Generation
	equal(t, "the next freeze names no link", storedStatus(t, client).Freeze.LinkDigest, constants.EmptyString)
	link.Generation = stampOf(again).Generation
	writesAnswer(t, "the link once the run froze the account anew", pinnedID, link, http.StatusConflict, frozen)
}

// An auth replica from before the stamp sends none: its writes on the pinned account pass only when no freeze holds
// and none ended within the grace, and an end that doesn't parse never lets one in.
func TestUnstampedWritesWaitOutAFreeze(t *testing.T) {
	frozen := string(constants.ErrBootstrapFrozen)
	client, generation := frozenAccount(t)
	writesAnswer(t, "while frozen", pinnedID, authdata.Stamp{}, http.StatusConflict, frozen)
	freezeCall(t, http.MethodDelete, fmt.Sprintf(generationBody, generation))
	writesAnswer(t, "right after the thaw", pinnedID, authdata.Stamp{}, http.StatusConflict, frozen)

	ended := func(expiresAt string) {
		status := storedStatus(t, client)
		status.Freeze.ExpiresAt = expiresAt
		setStatus(t, client, status)
	}
	ended(stamp(time.Now().Add(-constants.BootstrapUnstampedGrace - time.Second)))
	writesPassTheFence(t, "after the grace", authdata.Stamp{}, http.StatusOK)
	ended(garbledStamp)
	writesAnswer(t, "an unreadable end", pinnedID, authdata.Stamp{}, http.StatusConflict, frozen)
	writesAnswer(t, "an unreadable end, stamped", pinnedID, stampOf(generation), http.StatusConflict, frozen)
}

// An account never frozen takes unstamped writes, and before any pin nothing is fenced.
func TestOnlyThePinnedAccountIsFenced(t *testing.T) {
	installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t),
		active(otherID, otherEmail, false).seed(t))...)
	writesPassTheFence(t, "pinned, never frozen", authdata.Stamp{}, http.StatusOK)
	writesAnswer(t, "another account with a stamp", otherID, stampOf(three), http.StatusOK, constants.EmptyString)

	installFake(t, append(directory(t), configWith(t, nil), active(pinnedID, pinnedEmail, false).seed(t))...)
	writesAnswer(t, "unpinned", pinnedID, stampOf(three), http.StatusOK, constants.EmptyString)
}

func within[T any](t *testing.T, done <-chan T) T {
	t.Helper()
	select {
	case value := <-done:
		return value
	case <-time.After(flightDeadline):
		t.Fatal("nothing arrived in time")
		panic("unreachable")
	}
}

// A write already inside the exporter makes the freeze wait for it, so the revoke pass that follows sees what it wrote:
// nothing lands after the freeze returned.
func TestFreezeWaitsForAWriteInFlight(t *testing.T) {
	client, _, _ := recoveryAccount(t)
	act(t, requestID, complete, completeOnce, http.StatusOK)
	entered, held := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(held) })
	t.Cleanup(release)
	client.PrependReactor(verbCreate, v1alpha1.PasskeyMetadata.Plural, func(k8stesting.Action) (bool, runtime.Object, error) {
		close(entered)
		<-held
		return false, nil, nil
	})
	written, froze := make(chan int, one), make(chan error, one)
	go func() {
		written <- write(t, fencedWrites()["passkey"], pinnedID, authdata.Stamp{Generation: firstStamp}).Code
	}()
	within(t, entered)
	go func() {
		_, err := bootstrap.Freeze(requestID)
		froze <- err
	}()
	select {
	case <-froze:
		t.Fatal("the freeze returned while a write was in flight")
	case <-time.After(freezeWait):
	}
	release()
	equal(t, "the write in flight", within(t, written), http.StatusOK)
	if err := within(t, froze); err != nil {
		t.Fatalf("freeze = %v", err)
	}
	equal(t, generationLabel, storedStatus(t, client).Generation, int64(one))
	equal(t, "passkeys once frozen", countOf(t, client, v1alpha1.PasskeyMetadata), three)

	act(t, requestID, complete, completeRevoke, http.StatusOK)
	equal(t, "passkeys after the revoke", countOf(t, client, v1alpha1.PasskeyMetadata), one)
}

// The generation lives in the stored status, so a new exporter process refuses the same stamps the last one did.
func TestGenerationSurvivesARestart(t *testing.T) {
	status := pinned()
	status.Generation = three
	client := installFake(t, append(directory(t), configWith(t, status), active(pinnedID, pinnedEmail, true).seed(t))...)
	writesAnswer(t, "an earlier stamp", pinnedID, stampOf(two), http.StatusConflict, string(constants.ErrBootstrapStale))
	writesPassTheFence(t, "the stored generation", stampOf(three), http.StatusOK)
	equal(t, "the next freeze", freezeCall(t, http.MethodPost, freezeBody).Generation, int64(three+one))
	equal(t, "stored", storedStatus(t, client).Generation, int64(three+one))
}

// A freeze is named by its generation: one that lapsed or that a later freeze replaced is neither extended nor handed
// to a link, and thawing it leaves the later freeze in force.
func TestFreezeCallsNameTheirGeneration(t *testing.T) {
	lost := string(constants.ErrBootstrapFreezeLost)
	client, first := frozenAccount(t)
	extended := freezeCall(t, http.MethodPatch, fmt.Sprintf(generationBody, first))
	equal(t, "extended", extended.Generation, first)
	second := freezeCall(t, http.MethodPost, freezeBody).Generation
	equal(t, "a later freeze", second, first+one)

	for name, body := range map[string]string{
		"extend": fmt.Sprintf(generationBody, first),
		"link":   fmt.Sprintf(linkBody, first, linkDigest, linkWindow),
	} {
		w := serveAs(t, internal, http.MethodPatch, freezePath, body)
		equal(t, name+" the replaced freeze", w.Code, http.StatusConflict)
		equal(t, name+" reason", message(t, w), lost)
	}
	equal(t, "thawing the replaced freeze", freezeCall(t, http.MethodDelete, fmt.Sprintf(generationBody, first)).Generation, second)
	equal(t, "still frozen", storedStatus(t, client).Frozen(time.Now()), true)
	equal(t, "no digest", storedStatus(t, client).Freeze.LinkDigest, constants.EmptyString)

	status := storedStatus(t, client)
	status.Freeze.ExpiresAt = stamp(time.Now().Add(-time.Second))
	setStatus(t, client, status)
	w := serveAs(t, internal, http.MethodPatch, freezePath, fmt.Sprintf(generationBody, second))
	equal(t, "extend a lapsed freeze", w.Code, http.StatusConflict)
	equal(t, "lapsed reason", message(t, w), lost)
}

// A link's freeze lasts the window auth names, up to the longest the exporter allows.
func TestLinkWindowIsCapped(t *testing.T) {
	client, generation := frozenAccount(t)
	overlong := int((constants.BootstrapFreezeMaxWindow + time.Hour) / time.Second)
	freezeCall(t, http.MethodPatch, fmt.Sprintf(linkBody, generation, linkDigest, overlong))
	expires, err := time.Parse(time.RFC3339, storedStatus(t, client).Freeze.ExpiresAt)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "capped", expires.After(time.Now().Add(constants.BootstrapFreezeMaxWindow)), false)
	equal(t, "lasts the cap", expires.After(time.Now().Add(constants.BootstrapFreezeMaxWindow-time.Minute)), true)
}

func TestFreezeRouteRefusals(t *testing.T) {
	t.Run("no request", func(t *testing.T) {
		client, _, _ := recoveryAccount(t)
		w := serveAs(t, internal, http.MethodPost, freezePath, noRequestBody)
		equal(t, "status", w.Code, http.StatusBadRequest)
		equal(t, "reason", message(t, w), string(constants.ErrBootstrapFreezeRequest))
		equal(t, generationLabel, storedStatus(t, client).Generation, int64(none))
	})
	t.Run("a link with no window", func(t *testing.T) {
		client, generation := frozenAccount(t)
		for _, window := range []int{none, -linkWindow} {
			w := serveAs(t, internal, http.MethodPatch, freezePath, fmt.Sprintf(linkBody, generation, linkDigest, window))
			equal(t, "status", w.Code, http.StatusBadRequest)
			equal(t, "reason", message(t, w), string(constants.ErrBootstrapFreezeWindow))
		}
		equal(t, "still frozen", storedStatus(t, client).Frozen(time.Now()), true)
		equal(t, "no digest", storedStatus(t, client).Freeze.LinkDigest, constants.EmptyString)
	})
	t.Run("not pinned", func(t *testing.T) {
		installFake(t, append(directory(t), configWith(t, nil))...)
		equal(t, "status", serveAs(t, internal, http.MethodPost, freezePath, freezeBody).Code, http.StatusConflict)
	})
	t.Run("not JSON", func(t *testing.T) {
		recoveryAccount(t)
		for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodDelete} {
			equal(t, method, serveAs(t, internal, method, freezePath, notJSON).Code, http.StatusUnprocessableEntity)
		}
	})
	t.Run("the status can't be read", func(t *testing.T) {
		client, _, _ := recoveryAccount(t)
		failing(client, verbGet, v1alpha1.TelarkConfigMetadata.Plural)
		for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodDelete} {
			equal(t, method, serveAs(t, internal, method, freezePath, freezeBody).Code, http.StatusInternalServerError)
		}
		stamped := authdata.Stamp{Generation: firstStamp}
		writesAnswer(t, "nothing is admitted", pinnedID, stamped, http.StatusInternalServerError, constants.EmptyString)
	})
	t.Run("the CRD prunes the freeze", func(t *testing.T) {
		client, _, _ := recoveryAccount(t)
		pruneBootstrap(t, client)
		w := serveAs(t, internal, http.MethodPost, freezePath, freezeBody)
		equal(t, "status", w.Code, http.StatusInternalServerError)
		equal(t, "names the CRD chart", strings.Contains(w.Body.String(), string(constants.ErrBootstrapStatusPruned)), true)
	})
}

func anchorable(t *testing.T, userID, credential string, backupEligible bool) seed {
	t.Helper()
	return cr(t, v1alpha1.PasskeyMetadata, credential, map[string]any{constants.UserIDParam: userID,
		constants.FieldCredentialID: credential, constants.FieldPublicKey: "key-" + credential,
		constants.FieldBackupEligible: backupEligible, constants.FieldCreationTimestamp: stamp(time.Now().Add(-longAgo))})
}

// The first start of a release that has the anchor copies the pinned account's passkeys in, and no later start
// changes it.
func TestSeedAnchorCopiesThePinnedPasskeys(t *testing.T) {
	client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t),
		anchorable(t, pinnedID, "cred-synced", true), anchorable(t, pinnedID, "cred-bound", false),
		anchorable(t, otherID, "cred-other", false))...)
	if err := bootstrap.SeedAnchor(); err != nil {
		t.Fatal(err)
	}
	status := storedStatus(t, client)
	equal(t, anchoredLabel, len(status.Passkeys), two)
	equal(t, generationLabel, status.Generation, int64(none))
	for _, key := range status.Passkeys {
		equal(t, key.CredentialID+" public key", key.PublicKey, "key-"+key.CredentialID)
		equal(t, key.CredentialID+" added by", key.AddedBy, telarkconfig.BootstrapAddedBySeed)
		equal(t, key.CredentialID+" backup eligible", key.BackupEligible, key.CredentialID == "cred-synced")
		if _, err := time.Parse(time.RFC3339, key.AddedAt); err != nil {
			t.Errorf("addedAt = %q: %v", key.AddedAt, err)
		}
	}

	create(t, client, anchorable(t, pinnedID, "cred-later", false))
	if err := bootstrap.SeedAnchor(); err != nil {
		t.Fatal(err)
	}
	equal(t, "anchored after the next start", len(storedStatus(t, client).Passkeys), two)
}

// Nothing is seeded before the pin or for an account with no passkey.
func TestSeedAnchorLeavesTheRest(t *testing.T) {
	cases := map[string]struct {
		status *telarkconfig.BootstrapStatus
		seeds  []seed
	}{
		"not pinned": {nil, []seed{anchorable(t, pinnedID, "cred-1", false)}},
		"no passkey": {pinned(), nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			seeds := append(directory(t), configWith(t, c.status), active(pinnedID, pinnedEmail, true).seed(t))
			client := installFake(t, append(seeds, c.seeds...)...)
			if err := bootstrap.SeedAnchor(); err != nil {
				t.Fatal(err)
			}
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), none)
		})
	}
}

func TestSeedAnchorReportsWhatFailed(t *testing.T) {
	for name, resource := range map[string]string{
		"the status":   v1alpha1.TelarkConfigMetadata.Plural,
		"the passkeys": v1alpha1.PasskeyMetadata.Plural,
	} {
		t.Run(name, func(t *testing.T) {
			client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t),
				anchorable(t, pinnedID, "cred-1", false))...)
			for _, verb := range []string{verbGet, verbList} {
				failing(client, verb, resource)
			}
			if err := bootstrap.SeedAnchor(); err == nil {
				t.Fatal("seed = nil, want the failure")
			}
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), none)
		})
	}
}

// The passkey that pins the account is anchored with the pin, and the anchor then takes no passkey that isn't co-signed.
func TestFirstPasskeyAnchorsWithThePin(t *testing.T) {
	client := installFake(t, append(directory(t), configWith(t, nil), active(pinnedID, pinnedEmail, true).seed(t))...)
	addPasskey(t, pinnedID)
	status := storedStatus(t, client)
	equal(t, pinnedLabel, status.UserID, pinnedID)
	equal(t, anchoredLabel, len(status.Passkeys), one)
	equal(t, "public key", status.Passkeys[none].PublicKey, "AQID")
	equal(t, "a later passkey with no co-sign", postPasskey(t, pinnedID).Code, http.StatusConflict)
	equal(t, "anchored after it", len(storedStatus(t, client).Passkeys), one)
}

// The write that completes a recovery makes the kept passkey the whole anchor, moves the generation and ends the run's
// freeze, so the run's later thaw changes nothing and no stamp from before the end writes anything.
func TestCompletedRecoveryReplacesTheAnchor(t *testing.T) {
	client, before, after := recoveryAccount(t)
	status := storedStatus(t, client)
	status.Passkeys = []telarkconfig.BootstrapPasskey{{CredentialID: before, PublicKey: "key", AddedAt: stamp(time.Now()),
		AddedBy: telarkconfig.BootstrapAddedBySeed}}
	setStatus(t, client, status)
	frozen := freezeCall(t, http.MethodPost, freezeBody).Generation

	act(t, requestID, complete, fmt.Sprintf(keepBody, after), http.StatusOK)
	status = storedStatus(t, client)
	equal(t, requestLabel, status.Newest().State, telarkconfig.BootstrapStateCompleted)
	equal(t, anchoredLabel, len(status.Passkeys), one)
	equal(t, "kept", status.Passkeys[none].CredentialID, after)
	equal(t, "added by", status.Passkeys[none].AddedBy, requestID)
	equal(t, generationLabel, status.Generation, frozen+one)
	equal(t, "thawed", status.Frozen(time.Now()), false)

	equal(t, "the run's thaw", freezeCall(t, http.MethodDelete, fmt.Sprintf(generationBody, frozen)).Generation, frozen+one)
	writesAnswer(t, "stamped under the freeze", pinnedID, stampOf(frozen), http.StatusConflict, string(constants.ErrBootstrapStale))
	writesPassTheFence(t, "stamped since", stampOf(frozen+one), http.StatusConflict)
}

// A refused keep pass leaves the anchor, the generation and the freeze as they were.
func TestRefusedKeepLeavesTheAnchor(t *testing.T) {
	client, before, _ := recoveryAccount(t)
	frozen := freezeCall(t, http.MethodPost, freezeBody).Generation
	act(t, requestID, complete, fmt.Sprintf(keepBody, before), http.StatusConflict)
	status := storedStatus(t, client)
	equal(t, anchoredLabel, len(status.Passkeys), none)
	equal(t, generationLabel, status.Generation, frozen)
	equal(t, "frozen", status.Frozen(time.Now()), true)
}

// A replacement moves the anchor with the pin: the new account's passkeys replace the previous account's, and an
// account that has none yet anchors the first one it registers.
func TestReplacementMovesTheAnchor(t *testing.T) {
	for name, enrolled := range map[string]bool{"an enrolled account": true, "an account with no passkey": false} {
		t.Run(name, func(t *testing.T) {
			seeds := append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true, adminRoleID).seed(t),
				anchorable(t, pinnedID, "cred-previous", false), active(otherID, otherEmail, false, adminRoleID).seed(t))
			if enrolled {
				seeds = append(seeds, anchorable(t, otherID, "cred-next", false))
			}
			client := installFake(t, seeds...)
			if err := bootstrap.SeedAnchor(); err != nil {
				t.Fatal(err)
			}
			opened := open(t, otherEmail, http.StatusOK)
			approveSigned(t, client, opened.Request.ID, http.StatusOK)
			act(t, opened.Request.ID, complete, completeOnce, http.StatusOK)
			status := storedStatus(t, client)
			equal(t, pinnedLabel, status.UserID, otherID)
			if !enrolled {
				equal(t, anchoredLabel, len(status.Passkeys), none)
				addPasskey(t, otherID)
				status = storedStatus(t, client)
				equal(t, "added by", status.Passkeys[none].AddedBy, telarkconfig.BootstrapAddedBySeed)
			} else {
				equal(t, "added by", status.Passkeys[none].AddedBy, opened.Request.ID)
				equal(t, "credential", status.Passkeys[none].CredentialID, "cred-next")
			}
			equal(t, anchoredLabel, len(status.Passkeys), one)
			equal(t, generationLabel, status.Generation, int64(none))
		})
	}
}

// A failed anchor can't fail the passkey, saved by then, or its pin: it is logged, and the next start anchors.
func TestFirstPasskeyPinsWithoutTheAnchor(t *testing.T) {
	client := installFake(t, append(directory(t), configWith(t, nil), active(pinnedID, pinnedEmail, true).seed(t),
		anchorable(t, pinnedID, "cred-1", false))...)
	reactions := client.ReactionChain
	failing(client, verbList, v1alpha1.PasskeyMetadata.Plural)
	bootstrap.PinAtFirstPasskey(newOptimizer(t), pinnedID)
	status := storedStatus(t, client)
	equal(t, pinnedLabel, status.Pinned(), true)
	equal(t, anchoredLabel, len(status.Passkeys), none)

	client.ReactionChain = reactions
	if err := bootstrap.SeedAnchor(); err != nil {
		t.Fatal(err)
	}
	equal(t, "anchored at the next start", len(storedStatus(t, client).Passkeys), one)
}

// A replacement whose new anchor can't be read moves nothing: the pin and the anchor stay the previous account's.
func TestReplacementNeedsItsAnchor(t *testing.T) {
	client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true, adminRoleID).seed(t),
		anchorable(t, pinnedID, "cred-previous", false), active(otherID, otherEmail, false, adminRoleID).seed(t))...)
	if err := bootstrap.SeedAnchor(); err != nil {
		t.Fatal(err)
	}
	opened := open(t, otherEmail, http.StatusOK)
	approveSigned(t, client, opened.Request.ID, http.StatusOK)
	failing(client, verbList, v1alpha1.PasskeyMetadata.Plural)
	act(t, opened.Request.ID, complete, completeOnce, http.StatusInternalServerError)
	status := storedStatus(t, client)
	equal(t, pinnedLabel, status.UserID, pinnedID)
	equal(t, requestLabel, status.Newest().State, telarkconfig.BootstrapStateApproved)
	equal(t, "credential", status.Passkeys[none].CredentialID, "cred-previous")
}

// A passkey deleted between the keep pass's check and its deletes is no anchor: the pass is refused and removes
// nothing, so the recovery never completes with an empty anchor.
func TestKeepNeedsItsPasskeyAtTheDeletes(t *testing.T) {
	client, _, after := recoveryAccount(t)
	lists := none
	client.PrependReactor(verbList, v1alpha1.PasskeyMetadata.Plural, func(k8stesting.Action) (bool, runtime.Object, error) {
		lists++
		return lists > one, &unstructured.UnstructuredList{}, nil
	})
	act(t, requestID, complete, fmt.Sprintf(keepBody, after), http.StatusConflict)
	status := storedStatus(t, client)
	equal(t, requestLabel, status.Newest().Open(), true)
	equal(t, generationLabel, status.Generation, int64(none))
	equal(t, "sessions", countOf(t, client, v1alpha1.SessionMetadata), one)
}

// Auth and the pinned account read the anchor and the freeze; another Admin gets neither, as with the account's passkeys.
func TestAnchorAndFreezeAreNotForOtherAdmins(t *testing.T) {
	client, _ := frozenAccount(t)
	if err := bootstrap.SeedAnchor(); err != nil {
		t.Fatal(err)
	}
	anchored := len(storedStatus(t, client).Passkeys)
	for name, identity := range map[string]xauthz.Identity{pinnedID: adminSession(pinnedID), adminID: adminSession(adminID),
		"service": internal} {
		view := statusAs(t, identity)
		equal(t, name+" anchor", len(view.Passkeys), map[bool]int{true: none, false: anchored}[name == adminID])
		equal(t, name+" freeze", view.Freeze == nil, name == adminID)
	}
}
