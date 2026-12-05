package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	exporterauthz "github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
)

const (
	flagBackupEligible = 0x08
	syncedField        = `"backupEligible":true`
	boundField         = `"backupEligible":false`
	plainBody          = `{"credentialId":"%s","publicKey":"AQID","deviceName":"laptop","deviceType":"platform","backupEligible":%t}`
	syncedCredential   = "cred-synced"
	boundCredential    = "cred-bound"
	reasonLabel        = "reason"
)

// Sets the policy as the chart's value does, and puts the default back when the test ends.
func deviceBoundOnly(t *testing.T, on bool) {
	t.Helper()
	t.Cleanup(func() { _ = envmanager.InitDeviceBoundOnly() })
	t.Setenv(constants.DeviceBoundOnlyEnv, strconv.FormatBool(on))
	if err := envmanager.InitDeviceBoundOnly(); err != nil {
		t.Fatal(err)
	}
}

// A passkey create on the plain route, as auth sends the one it verified.
func plainPasskey(credential string, backupEligible bool) func(*testing.T, string) *http.Request {
	return func(t *testing.T, userID string) *http.Request {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, passkeysPath,
			strings.NewReader(fmt.Sprintf(plainBody, credential, backupEligible)))
		r.Header.Set(constants.HeaderUserID, userID)
		return r
	}
}

// Empty means off; anything else that is no boolean stops the exporter and names the variable and the value.
func TestDeviceBoundOnlyFromTheEnvironment(t *testing.T) {
	t.Cleanup(func() { _ = envmanager.InitDeviceBoundOnly() })
	cases := []struct {
		value string
		want  bool
		fails string
	}{
		{constants.EmptyString, false, constants.EmptyString},
		{" true ", true, constants.EmptyString},
		{"false", false, constants.EmptyString},
		{"yes", false, `BOOTSTRAP_DEVICE_BOUND_ONLY must be true or false, not "yes"`},
	}
	for _, c := range cases {
		t.Run(c.value, func(t *testing.T) {
			t.Setenv(constants.DeviceBoundOnlyEnv, c.value)
			err := envmanager.InitDeviceBoundOnly()
			if c.fails != constants.EmptyString {
				if err == nil || err.Error() != c.fails {
					t.Fatalf("err = %v, want %q", err, c.fails)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "on", envmanager.DeviceBoundOnly(), c.want)
		})
	}
}

// With the policy on, a seed leaves out every passkey that can be synced, and an account that has only such ones
// keeps an empty anchor.
func TestDeviceBoundOnlySeedsNoSyncedPasskey(t *testing.T) {
	for name, c := range map[string]struct {
		seeds []seed
		want  []string
	}{
		"one of each": {[]seed{anchorable(t, pinnedID, syncedCredential, true), anchorable(t, pinnedID, boundCredential, false)},
			[]string{boundCredential}},
		"synced only": {[]seed{anchorable(t, pinnedID, syncedCredential, true)}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			deviceBoundOnly(t, true)
			seeds := append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t))
			client := installFake(t, append(seeds, c.seeds...)...)
			if err := bootstrap.SeedAnchor(); err != nil {
				t.Fatal(err)
			}
			anchored := storedStatus(t, client).Passkeys
			equal(t, anchoredLabel, len(anchored), len(c.want))
			for i, credential := range c.want {
				equal(t, "anchored credential", anchored[i].CredentialID, credential)
			}
		})
	}
}

// With the policy on, the co-signed add refuses a passkey that can be synced before it reads the co-sign, and takes
// the same one once it is device-bound.
func TestDeviceBoundOnlyRefusesASyncedCoSignedAdd(t *testing.T) {
	deviceBoundOnly(t, true)
	client, add := anchoredAccount(t, asStored)
	w := add.send(t)
	equal(t, answerLabel, w.Code, http.StatusConflict)
	equal(t, reasonLabel, message(t, w), string(constants.ErrBootstrapDeviceBound))
	equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), one)
	equal(t, passkeyLabel, pinnedPasskeys(t, client), one)

	bound := strings.Replace(add.body(t), syncedField, boundField, one)
	equal(t, "a device-bound one", sendAdd(t, bound, add.generation).Code, http.StatusOK)
	equal(t, "anchored after it", len(storedStatus(t, client).Passkeys), two)
}

// With the policy on, the plain route stores no synced passkey that would be anchored: the pinned account's, a
// recovery link's, or the first one of a marked account, which pins it. Any other account's is stored as before.
func TestDeviceBoundOnlyRefusesASyncedFirstPasskey(t *testing.T) {
	synced, bound := plainPasskey(syncedCredential, true), plainPasskey(boundCredential, false)
	refused := func(t *testing.T, w *httptest.ResponseRecorder) {
		t.Helper()
		equal(t, answerLabel, w.Code, http.StatusConflict)
		equal(t, reasonLabel, message(t, w), string(constants.ErrBootstrapDeviceBound))
	}
	t.Run("the pinned account", func(t *testing.T) {
		deviceBoundOnly(t, true)
		client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t),
			active(otherID, otherEmail, false).seed(t))...)
		refused(t, write(t, synced, pinnedID, authdata.Stamp{Generation: firstStamp}))
		equal(t, passkeyLabel, countOf(t, client, v1alpha1.PasskeyMetadata), none)
		equal(t, "another account", write(t, synced, otherID, authdata.Stamp{}).Code, http.StatusOK)
		equal(t, "a device-bound one", write(t, bound, pinnedID, authdata.Stamp{Generation: firstStamp}).Code, http.StatusOK)
		equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), one)
	})
	t.Run("a recovery's link", func(t *testing.T) {
		deviceBoundOnly(t, true)
		client, _ := anchoredAccount(t, asStored)
		generation := freezeCall(t, http.MethodPost, freezeBody).Generation
		freezeCall(t, http.MethodPatch, fmt.Sprintf(linkBody, generation, linkDigest, linkWindow))
		through := authdata.Stamp{Generation: stampOf(generation).Generation, Link: linkDigest}
		refused(t, write(t, synced, pinnedID, through))
		equal(t, passkeyLabel, pinnedPasskeys(t, client), one)
		equal(t, "a device-bound one", write(t, bound, pinnedID, through).Code, http.StatusOK)
	})
	t.Run("a marked account before any pin", func(t *testing.T) {
		deviceBoundOnly(t, true)
		client := installFake(t, append(directory(t), configWith(t, nil), active(pinnedID, pinnedEmail, true).seed(t),
			active(otherID, otherEmail, false).seed(t))...)
		refused(t, write(t, synced, pinnedID, authdata.Stamp{}))
		equal(t, pinnedLabel, storedStatus(t, client).Pinned(), false)
		equal(t, "an account with no marker", write(t, synced, otherID, authdata.Stamp{}).Code, http.StatusOK)
		equal(t, "a device-bound one", write(t, bound, pinnedID, authdata.Stamp{}).Code, http.StatusOK)
		equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), one)
	})
	t.Run("an account that can't be read", func(t *testing.T) {
		deviceBoundOnly(t, true)
		client := installFake(t, append(directory(t), configWith(t, nil), active(pinnedID, pinnedEmail, true).seed(t))...)
		failing(client, verbGet, v1alpha1.UserMetadata.Plural)
		equal(t, answerLabel, write(t, synced, pinnedID, authdata.Stamp{}).Code, http.StatusInternalServerError)
		equal(t, passkeyLabel, countOf(t, client, v1alpha1.PasskeyMetadata), none)
	})
	t.Run("the policy off", func(t *testing.T) {
		client := installFake(t, append(directory(t), configWith(t, pinned()), active(pinnedID, pinnedEmail, true).seed(t))...)
		equal(t, answerLabel, write(t, synced, pinnedID, authdata.Stamp{Generation: firstStamp}).Code, http.StatusOK)
		equal(t, "backup eligible in the anchor", storedStatus(t, client).Passkeys[none].BackupEligible, true)
	})
}

// With the policy on, a synced passkey proves nothing, whether the anchor recorded it as one or its authenticator says
// so in what it signed: no session opens on it, and one it opened before resolves to nobody until the policy is off.
func TestDeviceBoundOnlyRefusesASyncedPasskeysAssertions(t *testing.T) {
	t.Run("the authenticator's flag", func(t *testing.T) {
		deviceBoundOnly(t, true)
		client, add := anchoredAccount(t, asStored)
		signIn := signInWith(add.signer)
		signIn.flags |= flagBackupEligible
		w := signIn.send(t)
		equal(t, answerLabel, w.Code, http.StatusForbidden)
		equal(t, reasonLabel, message(t, w), string(constants.ErrBootstrapSessionProof))
		equal(t, sessionsLabel, countOf(t, client, v1alpha1.SessionMetadata), none)
		equal(t, "device-bound", signInWith(add.signer).send(t).Code, http.StatusOK)
	})
	t.Run("the anchor's record", func(t *testing.T) {
		client, add := anchoredAccount(t, asStored)
		status := storedStatus(t, client)
		status.Passkeys[none].BackupEligible = true
		setStatus(t, client, status)
		equal(t, "opened with the policy off", signInWith(add.signer).send(t).Code, http.StatusOK)

		deviceBoundOnly(t, true)
		if _, err := exporterauthz.NewResolver().UserIDForToken(sessionToken); !errors.Is(err, xauthz.ErrSessionExpired) {
			t.Fatalf("resolve = %v, want %v", err, xauthz.ErrSessionExpired)
		}
		equal(t, readLabel, selfSession(t, sessionToken).Code, http.StatusGone)
		again := signInWith(add.signer)
		again.token, again.signedToken = otherToken, otherToken
		equal(t, "a new sign-in", again.send(t).Code, http.StatusForbidden)
		equal(t, sessionsLabel, countOf(t, client, v1alpha1.SessionMetadata), one)

		deviceBoundOnly(t, false)
		userID, err := exporterauthz.NewResolver().UserIDForToken(sessionToken)
		if err != nil {
			t.Fatalf("resolve with the policy off = %v", err)
		}
		equal(t, resolvedLabel, userID, pinnedID)
	})
}
