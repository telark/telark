package handlers

import (
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/services/auth/internal/bootstrap"
	"github.com/telark/telark/services/auth/internal/constants"
	authhelper "github.com/telark/telark/services/auth/internal/helpers/auth"
	redishelper "github.com/telark/telark/services/auth/internal/helpers/redis"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
	"github.com/telark/telark/services/auth/internal/tests/testutil"
)

const (
	addAction         = "add-passkey"
	heldTTL           = 2 * time.Minute
	answerLabel       = "answer"
	heldLabel         = "held"
	startLabel        = "start"
	addsLabel         = "adds sent"
	passkeysLabel     = "passkeys saved"
	registrationLabel = "registration"
)

var (
	heldCredential = base64.RawURLEncoding.EncodeToString([]byte(pendingCredID))
	heldKey        = constants.RedisKeyPrefixHeldPasskey + heldCredential
)

// The pinned account, whose one passkey (signing with priv) the exporter anchored.
func anchoredDirectory(t *testing.T, priv *ecdsa.PrivateKey) *testutil.FakeExporter {
	t.Helper()
	fake := pinnedDirectory(t, priv, telarkconfig.BootstrapStateCompleted)
	has := fake.Credentials[bootstrapID][constants.DefaultInitValue]
	fake.Bootstrap.Passkeys = []telarkconfig.BootstrapPasskey{{CredentialID: has.CredentialID, PublicKey: has.PublicKey,
		AddedAt: fake.Bootstrap.PinnedAt, AddedBy: telarkconfig.BootstrapAddedBySeed}}
	redisServer.Del(heldKey)
	t.Cleanup(func() { redisServer.Del(heldKey) })
	return fake
}

// The bootstrap account registers a passkey through a link it made for itself, and what auth answers.
func registerThrough(t *testing.T, link string) *httptest.ResponseRecorder {
	t.Helper()
	return finishWith(t, challengeOf(t, startWith(link)), webauthnHost)
}

func ownLink(t *testing.T) string {
	t.Helper()
	link, _, err := authhelper.CreateEnrollToken(bootstrapID)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

// Starts the co-sign of the held passkey and finishes it with an assertion by priv, posted for action.
func coSign(t *testing.T, priv *ecdsa.PrivateKey, flags byte, posted string) int {
	t.Helper()
	_, challenge := startApproval(t, heldCredential, addAction)
	return finishApproval(t, heldCredential, approvalBody(t, priv, flags, challenge, posted))
}

// Once its anchor holds a passkey, the pinned account's new one is not saved at registration: auth holds it, signed,
// and answers 202. An anchored passkey's user-verified assertion over the held id, key and issue time then sends it to
// the exporter with that assertion, once, and with the stamp of the ceremony that registered it.
func TestPinnedAccountCoSignsItsNewPasskey(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	priv := testutil.NewP256Key(t)
	fake := anchoredDirectory(t, priv)
	testutil.StubBackend(t, fake)
	link := ownLink(t)

	rec := registerThrough(t, link)
	testutil.Equal(t, registrationLabel, rec.Code, http.StatusAccepted)
	var asked bootstrapeps.CoSignResult
	if err := json.Unmarshal(rec.Body.Bytes(), &asked); err != nil {
		t.Fatal(err)
	}
	testutil.Equal(t, "ceremony to run", asked, bootstrapeps.CoSignResult{CredentialID: heldCredential, Action: addAction})
	testutil.Equal(t, passkeysLabel, fake.PasskeyCount(bootstrapID), constants.DefaultInitValue)
	testutil.Equal(t, "writes before the co-sign", len(fake.Stamps()), constants.DefaultInitValue)
	testutil.Equal(t, "held for", redisServer.TTL(heldKey), heldTTL)
	raw, signed := redishelper.VerifyEntry(heldKey, stored(t, heldKey))
	var held struct {
		Passkey  authdata.Passkey `json:"passkey"`
		IssuedAt string           `json:"issuedAt"`
	}
	if err := json.Unmarshal([]byte(raw), &held); err != nil || !signed {
		t.Fatalf("held entry = %q (signed %t): %v", raw, signed, err)
	}

	start, challenge := startApproval(t, heldCredential, addAction)
	testutil.Equal(t, startLabel, start.Code, http.StatusOK)
	binding := authdata.BindingOf(heldCredential, addAction, held.Passkey.PublicKey, held.IssuedAt)
	testutil.Equal(t, "challenge binds the held key and issue time", authdata.Bound(challenge, binding), true)
	body := approvalBody(t, priv, flagVerified, challenge, addAction)
	testutil.Equal(t, "co-sign", finishApproval(t, heldCredential, body), http.StatusOK)

	added := fake.Added()
	testutil.Equal(t, addsLabel, len(added), constants.DefaultIncrementValue)
	sent := added[constants.DefaultInitValue]
	testutil.Equal(t, "passkey sent", fmt.Sprint(sent.Passkey.UserID, sent.Passkey.CredentialID, sent.Passkey.PublicKey, sent.Passkey.DeviceName),
		fmt.Sprint(bootstrapID, heldCredential, held.Passkey.PublicKey, deviceName))
	testutil.Equal(t, "issue time sent", sent.IssuedAt, held.IssuedAt)
	testutil.Equal(t, "assertion sent", string(sent.Assertion), body)
	through := authdata.Stamp{Generation: fake.BootstrapNow().Stamp(), Link: tokenDigest(link)}
	testutil.Equal(t, "stamped writes", fmt.Sprint(fake.Stamps()), fmt.Sprint([]testutil.StampedWrite{
		{Write: testutil.WriteIdentity, Stamp: through}, {Write: testutil.WritePasskey, Stamp: through},
	}))
	testutil.Equal(t, heldLabel, redisServer.Exists(heldKey), false)
	testutil.Equal(t, "the assertion again", finishApproval(t, heldCredential, body), http.StatusUnauthorized)
	again, _ := startApproval(t, heldCredential, addAction)
	testutil.Equal(t, "a second co-sign", again.Code, http.StatusNotFound)
	testutil.Equal(t, addsLabel, len(fake.Added()), constants.DefaultIncrementValue)
}

// A passkey is held only where the exporter would refuse it unsigned: an account with no anchor yet, another account
// and the registration a recovery's link opened are saved as before.
func TestOnlyAnAnchoredAccountsPasskeyIsHeld(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	cases := map[string]func(t *testing.T, fake *testutil.FakeExporter) string{
		"no anchor yet": func(t *testing.T, fake *testutil.FakeExporter) string {
			fake.Bootstrap.Passkeys = nil
			testutil.StubBackend(t, fake)
			return ownLink(t)
		},
		"a recovery's link": func(t *testing.T, fake *testutil.FakeExporter) string {
			asRecovery(fake, time.Now().Add(-pastTheMark))
			testutil.StubBackend(t, fake)
			link := bootstrapLink(t)
			frozenForLink(fake, link)
			return link
		},
	}
	for name, prepare := range cases {
		t.Run(name, func(t *testing.T) {
			fake := anchoredDirectory(t, testutil.NewP256Key(t))
			testutil.Equal(t, registrationLabel, registerThrough(t, prepare(t, fake)).Code, http.StatusCreated)
			testutil.Equal(t, passkeysLabel, fake.PasskeyCount(bootstrapID), constants.DefaultIncrementValue)
			testutil.Equal(t, heldLabel, redisServer.Exists(heldKey), false)
		})
	}
}

// One co-sign attempt on a passkey the registration just held: what auth answers, how many adds reach the exporter and
// whether the passkey is still held afterwards.
type coSignCase struct {
	name string
	run  func(t *testing.T, fake *testutil.FakeExporter) int
	want int
	adds int
	held bool
}

func runCoSignCases(t *testing.T, priv *ecdsa.PrivateKey, cases []coSignCase) {
	t.Helper()
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := anchoredDirectory(t, priv)
			if c.want == http.StatusForbidden || c.want == http.StatusInternalServerError {
				fake.AddAnswer = c.want
			}
			testutil.StubBackend(t, fake)
			testutil.Equal(t, registrationLabel, registerThrough(t, ownLink(t)).Code, http.StatusAccepted)
			testutil.Equal(t, answerLabel, c.run(t, fake), c.want)
			testutil.Equal(t, addsLabel, len(fake.Added()), c.adds)
			testutil.Equal(t, heldLabel, redisServer.Exists(heldKey), c.held)
			testutil.Equal(t, passkeysLabel, fake.PasskeyCount(bootstrapID), constants.DefaultInitValue)
		})
	}
}

// The co-sign is one user-verified assertion by the account over this held passkey. One that auth refuses reaches no
// exporter and leaves the passkey held for the next try, and an entry auth didn't sign, or can't read, starts nothing.
func TestRefusedCoSignLeavesThePasskeyHeld(t *testing.T) {
	priv := testutil.NewP256Key(t)
	runCoSignCases(t, priv, []coSignCase{
		{"an entry auth didn't sign", func(t *testing.T, _ *testutil.FakeExporter) int {
			plant(t, heldKey, unreadableEntry)
			start, _ := startApproval(t, heldCredential, addAction)
			return start.Code
		}, http.StatusNotFound, constants.DefaultInitValue, true},
		{"a held entry Redis can't read", func(t *testing.T, _ *testutil.FakeExporter) int {
			redisServer.Del(heldKey)
			if _, err := redisServer.Lpush(heldKey, unreadableEntry); err != nil {
				t.Fatal(err)
			}
			start, _ := startApproval(t, heldCredential, addAction)
			return start.Code
		}, http.StatusServiceUnavailable, constants.DefaultInitValue, true},
		{"no user verification", func(t *testing.T, _ *testutil.FakeExporter) int { return coSign(t, priv, flagPresent, addAction) },
			http.StatusUnauthorized, constants.DefaultInitValue, true},
		{"another key's signature", func(t *testing.T, _ *testutil.FakeExporter) int {
			return coSign(t, testutil.NewP256Key(t), flagVerified, addAction)
		}, http.StatusUnauthorized, constants.DefaultInitValue, true},
		{"posted as an approval", func(t *testing.T, _ *testutil.FakeExporter) int { return coSign(t, priv, flagVerified, approveAction) },
			http.StatusUnauthorized, constants.DefaultInitValue, true},
	})
}

// A verified assertion spends the held passkey whatever follows: it is sent once, only if the challenge was bound to
// it, and the exporter's answer is relayed.
func TestVerifiedCoSignSpendsTheHeldPasskey(t *testing.T) {
	priv := testutil.NewP256Key(t)
	finishAfter := func(t *testing.T, between func()) int {
		t.Helper()
		_, challenge := startApproval(t, heldCredential, addAction)
		between()
		return finishApproval(t, heldCredential, approvalBody(t, priv, flagVerified, challenge, addAction))
	}
	sent := func(t *testing.T, _ *testutil.FakeExporter) int { return coSign(t, priv, flagVerified, addAction) }
	runCoSignCases(t, priv, []coSignCase{
		{"a failed try, then the account's own", func(t *testing.T, _ *testutil.FakeExporter) int {
			coSign(t, priv, flagPresent, addAction)
			return coSign(t, priv, flagVerified, addAction)
		}, http.StatusOK, constants.DefaultIncrementValue, false},
		{"the held passkey was registered again meanwhile", func(t *testing.T, _ *testutil.FakeExporter) int {
			return finishAfter(t, func() {
				testutil.Equal(t, registrationLabel, registerThrough(t, ownLink(t)).Code, http.StatusAccepted)
			})
		}, http.StatusUnauthorized, constants.DefaultInitValue, false},
		{"the held passkey lapsed meanwhile", func(t *testing.T, _ *testutil.FakeExporter) int {
			return finishAfter(t, func() { redisServer.Del(heldKey) })
		}, http.StatusNotFound, constants.DefaultInitValue, false},
		{"the account is gone", func(t *testing.T, fake *testutil.FakeExporter) int {
			return finishAfter(t, func() { fake.RemoveUser(bootstrapID) })
		}, http.StatusServiceUnavailable, constants.DefaultInitValue, false},
		{"the exporter refuses the co-sign", sent, http.StatusForbidden, constants.DefaultIncrementValue, false},
		{"the exporter fails", sent, http.StatusInternalServerError, constants.DefaultIncrementValue, false},
	})
}

// Nothing starts for a passkey nobody registered, or for an action auth doesn't know.
func TestCoSignNeedsAHeldPasskey(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	testutil.StubBackend(t, anchoredDirectory(t, testutil.NewP256Key(t)))
	start, _ := startApproval(t, heldCredential, addAction)
	testutil.Equal(t, startLabel, start.Code, http.StatusNotFound)
	unknown, _ := startApproval(t, heldCredential, "add")
	testutil.Equal(t, "an unknown action", unknown.Code, http.StatusBadRequest)
}

// A registration that can't tell whether its passkey must be held saves nothing: it answers 503. The status read that
// decides is a registration's last, so a second registration's fails at twice the reads the first one made.
func TestRegistrationFailsWhenThePasskeyCantBeHeld(t *testing.T) {
	initWebAuthn(t)
	t.Setenv(constants.EnvRPName, rpName)
	fake := anchoredDirectory(t, testutil.NewP256Key(t))
	testutil.StubBackend(t, fake)
	testutil.Equal(t, registrationLabel, registerThrough(t, ownLink(t)).Code, http.StatusAccepted)
	redisServer.Del(heldKey)
	fake.FailBootstrapRead(fake.BootstrapReads() + fake.BootstrapReads())
	testutil.Equal(t, "registration with the status unreadable", registerThrough(t, ownLink(t)).Code, http.StatusServiceUnavailable)
	testutil.Equal(t, heldLabel, redisServer.Exists(heldKey), false)
	testutil.Equal(t, passkeysLabel, fake.PasskeyCount(bootstrapID), constants.DefaultInitValue)
	testutil.Equal(t, "writes", len(fake.Stamps()), constants.DefaultInitValue)
}

// Hold fails closed: with the bootstrap status unreadable, or no key to sign the entry with, it holds nothing and
// reports the backend unavailable, so the caller saves nothing.
func TestHoldFailsClosed(t *testing.T) {
	passkey := &authdata.Passkey{UserID: bootstrapID, CredentialID: heldCredential}
	for name, breakIt := range map[string]func(t *testing.T, fake *testutil.FakeExporter){
		"status unreadable": func(_ *testing.T, fake *testutil.FakeExporter) { fake.SetDown(true) },
		"Redis refuses the entry": func(t *testing.T, _ *testutil.FakeExporter) {
			redisServer.SetError("READONLY")
			t.Cleanup(func() { redisServer.SetError(constants.EmptyString) })
		},
		"no signing key": func(t *testing.T, _ *testutil.FakeExporter) {
			t.Setenv(dataconstants.EnvAuthSigningKey, constants.EmptyString)
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake := anchoredDirectory(t, testutil.NewP256Key(t))
			testutil.StubBackend(t, fake)
			breakIt(t, fake)
			held, err := bootstrap.Hold(passkey, authdata.Stamp{})
			if held || !errors.Is(err, shared.ErrBackendUnavailable) {
				t.Fatalf("hold = %t, %v, want the backend unavailable", held, err)
			}
			testutil.Equal(t, heldLabel, redisServer.Exists(heldKey), false)
		})
	}
}
