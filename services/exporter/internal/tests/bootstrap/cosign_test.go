package bootstrap

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/fxamacker/cbor/v2"
	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	"github.com/telark/telark/services/exporter/internal/informers"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
	k8scache "k8s.io/client-go/tools/cache"
)

const (
	addPath         = basePath + "/passkeys"
	flagPresent     = 0x01
	flagVerified    = 0x04
	assertCeremony  = "webauthn.get"
	createCeremony  = "webauthn.create"
	coseKeyType     = 1
	coseAlgorithm   = 3
	coseCurve       = -1
	coseX           = -2
	coseY           = -3
	coseEC2         = 2
	coseES256       = -7
	coseP256        = 1
	coordinateBytes = 32
	anchoredName    = "anchored-passkey"
	addedName       = "added-passkey"
	strangerName    = "stranger-passkey"
	coSignWindow    = 5 * time.Minute
	staleStamp      = "7"
	passkeyLabel    = "passkeys stored"
	answerLabel     = "answer"
	// An empty CBOR map, as an extension output after the key, and three bytes that are no COSE key.
	extensionByte = 0xa0
	notAKey       = "AQID"
	// A passkey delete's body: as the passkeys page sends it, and for an account's last passkey.
	deleteBody      = "{}"
	forceDeleteBody = `{"forceLastDelete":true}`
)

// An authenticator: the key it signs with and the credential id it answers to, as a passkey stores it.
type signer struct {
	priv       *ecdsa.PrivateKey
	credential string
}

func newSigner(t *testing.T, name string) signer {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return signer{priv: priv, credential: base64.RawURLEncoding.EncodeToString([]byte(name))}
}

// The COSE key as authData carries it, followed by trailing, as passkeys stored before 0.1.2 can be. The map's
// encoding order varies, so a test takes the key once.
func (s signer) publicKey(t *testing.T, trailing ...byte) string {
	t.Helper()
	x, y := make([]byte, coordinateBytes), make([]byte, coordinateBytes)
	key, err := cbor.Marshal(map[int]any{coseKeyType: coseEC2, coseAlgorithm: coseES256, coseCurve: coseP256,
		coseX: s.priv.X.FillBytes(x), coseY: s.priv.Y.FillBytes(y)})
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(append(key, trailing...))
}

func (s signer) stored(t *testing.T, userID, publicKey string) seed {
	t.Helper()
	return cr(t, v1alpha1.PasskeyMetadata, strings.ToLower(s.credential), map[string]any{constants.UserIDParam: userID,
		constants.FieldCredentialID: s.credential, constants.FieldPublicKey: publicKey,
		constants.FieldCreationTimestamp: stamp(time.Now().Add(-longAgo))})
}

// What a browser posts once the authenticator signed a challenge that ends in binding.
func (s signer) assertion(t *testing.T, flags byte, ceremony string, binding [sha256.Size]byte) map[string]any {
	t.Helper()
	enc := base64.RawURLEncoding.EncodeToString
	rpIDHash := sha256.Sum256([]byte("telark.example.com"))
	authData := binary.BigEndian.AppendUint32(append(rpIDHash[:], flags), one)
	clientData, err := json.Marshal(map[string]any{"type": ceremony,
		"challenge": enc(append(make([]byte, dataconstants.ChallengeRandomBytes), binding[:]...)), "origin": "https://telark.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	clientDataHash := sha256.Sum256(clientData)
	digest := sha256.Sum256(slices.Concat(authData, clientDataHash[:]))
	signature, err := ecdsa.SignASN1(rand.Reader, s.priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"id": s.credential, "rawId": s.credential, "type": "public-key", "action": bootstrapeps.ActionAddPasskey,
		"response": map[string]any{"authenticatorData": enc(authData), "clientDataJSON": enc(clientData), "signature": enc(signature)}}
}

// One co-signed add as auth sends it: the passkey asked for, and what the signer signed for.
type coSign struct {
	userID, credential, publicKey, issuedAt string
	signer                                  signer
	signedKey, signedAt, ceremony           string
	flags                                   byte
	generation                              string
	assertion                               any
}

func (c coSign) body(t *testing.T) string {
	t.Helper()
	assertion := c.assertion
	if assertion == nil {
		binding := authdata.BindingOf(c.credential, bootstrapeps.ActionAddPasskey, c.signedKey, c.signedAt)
		assertion = c.signer.assertion(t, c.flags, c.ceremony, binding)
	}
	raw, err := json.Marshal(map[string]any{"issuedAt": c.issuedAt, "assertion": assertion, "passkey": map[string]any{
		"userId": c.userID, "credentialId": c.credential, "publicKey": c.publicKey, "deviceName": "laptop",
		"deviceType": "platform", "backupEligible": true,
	}})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (c coSign) send(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	return sendAdd(t, c.body(t), c.generation)
}

func sendAdd(t *testing.T, body, generation string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, addPath, strings.NewReader(body))
	r.Header.Set(dataconstants.HeaderAuthGeneration, generation)
	return serve(t, r.WithContext(xauthz.WithIdentity(r.Context(), internal)))
}

// The pinned account with one passkey, anchored under anchoredKey, and the add its authenticator co-signs now.
func anchoredAccount(t *testing.T, anchoredKey func(*testing.T, signer) string) (*dynamicfake.FakeDynamicClient, coSign) {
	t.Helper()
	anchored, added := newSigner(t, anchoredName), newSigner(t, addedName)
	key := anchoredKey(t, anchored)
	status := pinned()
	status.Passkeys = []telarkconfig.BootstrapPasskey{{CredentialID: anchored.credential, PublicKey: key,
		AddedAt: stamp(time.Now().Add(-time.Hour)), AddedBy: telarkconfig.BootstrapAddedBySeed}}
	client := installFake(t, append(directory(t), configWith(t, status), active(pinnedID, pinnedEmail, true).seed(t),
		anchored.stored(t, pinnedID, key), active(otherID, otherEmail, false).seed(t))...)
	issuedAt, addedKey := stamp(time.Now()), added.publicKey(t)
	return client, coSign{userID: pinnedID, credential: added.credential, publicKey: addedKey, issuedAt: issuedAt,
		signer: anchored, signedKey: addedKey, signedAt: issuedAt, ceremony: assertCeremony,
		flags: flagPresent | flagVerified, generation: firstStamp}
}

func asStored(t *testing.T, s signer) string { return s.publicKey(t) }

func pinnedPasskeys(t *testing.T, client *dynamicfake.FakeDynamicClient) int {
	t.Helper()
	md := v1alpha1.PasskeyMetadata
	list, err := client.Resource(gvrOf(md)).Namespace(md.Namespace).List(t.Context(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return len(slices.DeleteFunc(list.Items, func(item unstructured.Unstructured) bool {
		owner, _, _ := unstructured.NestedString(item.Object, constants.SpecField, constants.UserIDParam)
		return owner != pinnedID
	}))
}

// A passkey an anchored one signed for joins the anchor and is stored, whether the anchored key is stored as today or
// with the extension bytes a passkey from before 0.1.2 can carry after it.
func TestCoSignedPasskeyJoinsTheAnchor(t *testing.T) {
	for name, anchoredKey := range map[string]func(*testing.T, signer) string{
		"an anchored key as stored today":         asStored,
		"an anchored key with bytes after itself": func(t *testing.T, s signer) string { return s.publicKey(t, extensionByte) },
	} {
		t.Run(name, func(t *testing.T) {
			client, add := anchoredAccount(t, anchoredKey)
			w := add.send(t)
			if w.Code != http.StatusOK {
				t.Fatalf("add = %d %s", w.Code, w.Body.String())
			}
			status := storedStatus(t, client)
			equal(t, anchoredLabel, len(status.Passkeys), two)
			equal(t, "the anchored entry", status.Passkeys[one], telarkconfig.BootstrapPasskey{CredentialID: add.credential,
				PublicKey: add.publicKey, AddedAt: status.Passkeys[one].AddedAt, AddedBy: telarkconfig.BootstrapAddedByCoSign,
				BackupEligible: true})
			equal(t, passkeyLabel, pinnedPasskeys(t, client), two)
			equal(t, "the same co-sign again", add.send(t).Code, http.StatusConflict)
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), two)
		})
	}
}

// The exporter takes no passkey on auth's word: whatever doesn't prove that an anchored passkey signed for this key,
// with the user verified and minutes ago, is refused, and neither the anchor nor the stored passkeys change.
func TestAddNeedsAnAnchoredCoSign(t *testing.T) {
	stranger := newSigner(t, strangerName)
	cases := []struct {
		name   string
		change func(t *testing.T, add *coSign)
		want   int
		reason string
	}{
		{"another key signs under the anchored id", func(_ *testing.T, add *coSign) { add.signer.priv = stranger.priv },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"a passkey outside the anchor signs", func(_ *testing.T, add *coSign) { add.signer = stranger },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"signed for another key", func(t *testing.T, add *coSign) { add.signedKey = stranger.publicKey(t) },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"signed for another issue time", func(_ *testing.T, add *coSign) { add.signedAt = stamp(time.Now().Add(-time.Minute)) },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"no user verification", func(_ *testing.T, add *coSign) { add.flags = flagPresent },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"no user presence", func(_ *testing.T, add *coSign) { add.flags = flagVerified },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"a registration's signature", func(_ *testing.T, add *coSign) { add.ceremony = createCeremony },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"issued too long ago", func(_ *testing.T, add *coSign) {
			add.issuedAt = stamp(time.Now().Add(-coSignWindow - time.Minute))
			add.signedAt = add.issuedAt
		}, http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"issued too far ahead", func(_ *testing.T, add *coSign) {
			add.issuedAt = stamp(time.Now().Add(coSignWindow + time.Minute))
			add.signedAt = add.issuedAt
		}, http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"an issue time that is no time", func(_ *testing.T, add *coSign) { add.issuedAt, add.signedAt = "yesterday", "yesterday" },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"a new key that is no COSE key", func(_ *testing.T, add *coSign) { add.publicKey, add.signedKey = notAKey, notAKey },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"a new key that is no base64", func(_ *testing.T, add *coSign) { add.publicKey, add.signedKey = "?", "?" },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"no assertion", func(_ *testing.T, add *coSign) { add.assertion = map[string]any{} },
			http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"another account", func(_ *testing.T, add *coSign) { add.userID = otherID },
			http.StatusConflict, string(constants.ErrBootstrapNoAnchor)},
		{"a passkey the anchor holds", func(_ *testing.T, add *coSign) { add.credential = add.signer.credential },
			http.StatusConflict, string(constants.ErrBootstrapAnchored)},
		{"a stamp from before a freeze", func(_ *testing.T, add *coSign) { add.generation = staleStamp },
			http.StatusConflict, string(constants.ErrBootstrapStale)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, add := anchoredAccount(t, asStored)
			c.change(t, &add)
			w := add.send(t)
			equal(t, answerLabel, w.Code, c.want)
			equal(t, "reason", message(t, w), c.reason)
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), one)
			equal(t, passkeyLabel, pinnedPasskeys(t, client), one)
		})
	}
}

// An anchored entry whose key can't be read proves nothing, and neither a full anchor nor an empty one takes a
// co-signed passkey: the first passkey of an account is anchored by its registration, not here.
func TestAddNeedsAUsableAnchor(t *testing.T) {
	cases := []struct {
		name   string
		anchor func(t *testing.T, anchored telarkconfig.BootstrapPasskey) []telarkconfig.BootstrapPasskey
		want   int
		reason string
	}{
		{"an anchored key that is no COSE key", func(_ *testing.T, anchored telarkconfig.BootstrapPasskey) []telarkconfig.BootstrapPasskey {
			anchored.PublicKey = notAKey
			return []telarkconfig.BootstrapPasskey{anchored}
		}, http.StatusForbidden, string(constants.ErrBootstrapCoSign)},
		{"a full anchor", func(_ *testing.T, anchored telarkconfig.BootstrapPasskey) []telarkconfig.BootstrapPasskey {
			full := []telarkconfig.BootstrapPasskey{anchored}
			for i := len(full); i < constants.BootstrapAnchorKept; i++ {
				other := anchored
				other.CredentialID = fmt.Sprintf("cred-%d", i)
				full = append(full, other)
			}
			return full
		}, http.StatusConflict, string(constants.ErrBootstrapAnchorFull)},
		{"an empty anchor", func(*testing.T, telarkconfig.BootstrapPasskey) []telarkconfig.BootstrapPasskey { return nil },
			http.StatusConflict, string(constants.ErrBootstrapNoAnchor)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, add := anchoredAccount(t, asStored)
			status := storedStatus(t, client)
			status.Passkeys = c.anchor(t, status.Passkeys[none])
			setStatus(t, client, status)
			w := add.send(t)
			equal(t, answerLabel, w.Code, c.want)
			equal(t, "reason", message(t, w), c.reason)
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), len(status.Passkeys))
			equal(t, passkeyLabel, pinnedPasskeys(t, client), one)
		})
	}
}

func TestAddRefusesMalformedBodies(t *testing.T) {
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"not JSON":         {notJSON, http.StatusUnprocessableEntity},
		"an unknown field": {`{"passkey":{},"keep":true}`, http.StatusBadRequest},
		"no passkey":       {`{"issuedAt":"2026-01-01T00:00:00Z"}`, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := anchoredAccount(t, asStored)
			equal(t, answerLabel, sendAdd(t, c.body, firstStamp).Code, c.want)
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), one)
		})
	}
}

// The anchor takes the passkey first, so one whose store then fails (a body the passkey route refuses, an API server
// that is down) loses its entry again: nothing stays anchored that isn't stored.
func TestFailedStoreTakesTheAnchorEntryBack(t *testing.T) {
	for name, c := range map[string]struct {
		breakStore func(client *dynamicfake.FakeDynamicClient, body string) string
		want       int
	}{
		"a device type the passkey route refuses": {func(_ *dynamicfake.FakeDynamicClient, body string) string {
			return strings.Replace(body, `"platform"`, `"watch"`, one)
		}, http.StatusBadRequest},
		"the API server refuses the create": {func(client *dynamicfake.FakeDynamicClient, body string) string {
			failing(client, verbCreate, v1alpha1.PasskeyMetadata.Plural)
			return body
		}, http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			client, add := anchoredAccount(t, asStored)
			equal(t, answerLabel, sendAdd(t, c.breakStore(client, add.body(t)), add.generation).Code, c.want)
			equal(t, anchoredLabel, len(storedStatus(t, client).Passkeys), one)
			equal(t, passkeyLabel, pinnedPasskeys(t, client), one)
		})
	}
}

// Once the pinned account has an anchor, the plain passkey route stores nothing for it: only the registration a
// recovery's link opened passes, and an anchor that can't be read admits nothing.
func TestUnsignedPasskeyIsRefusedOnceAnchored(t *testing.T) {
	plain := fencedWrites()["passkey"]
	t.Run("no co-sign", func(t *testing.T) {
		client, _ := anchoredAccount(t, asStored)
		w := write(t, plain, pinnedID, authdata.Stamp{Generation: firstStamp})
		equal(t, answerLabel, w.Code, http.StatusConflict)
		equal(t, "reason", message(t, w), string(constants.ErrBootstrapUnsigned))
		equal(t, passkeyLabel, pinnedPasskeys(t, client), one)
		equal(t, "another account", write(t, plain, otherID, authdata.Stamp{}).Code, http.StatusOK)
	})
	t.Run("the recovery's link", func(t *testing.T) {
		client, _ := anchoredAccount(t, asStored)
		generation := freezeCall(t, http.MethodPost, freezeBody).Generation
		freezeCall(t, http.MethodPatch, fmt.Sprintf(linkBody, generation, linkDigest, linkWindow))
		through := authdata.Stamp{Generation: stampOf(generation).Generation, Link: linkDigest}
		equal(t, answerLabel, write(t, plain, pinnedID, through).Code, http.StatusOK)
		equal(t, passkeyLabel, pinnedPasskeys(t, client), two)
	})
	t.Run("its last passkey deleted by force", func(t *testing.T) {
		client, add := anchoredAccount(t, asStored)
		equal(t, "delete", deletePasskey(t, pinnedID, add.signer.credential, forceDeleteBody), http.StatusOK)
		w := write(t, plain, pinnedID, authdata.Stamp{Generation: firstStamp})
		equal(t, answerLabel, w.Code, http.StatusConflict)
		equal(t, "reason", message(t, w), string(constants.ErrBootstrapUnsigned))
		equal(t, passkeyLabel, pinnedPasskeys(t, client), none)
	})
	t.Run("the anchor unreadable", func(t *testing.T) {
		client, _ := anchoredAccount(t, asStored)
		reads := none
		client.PrependReactor(verbGet, v1alpha1.TelarkConfigMetadata.Plural, func(k8stesting.Action) (bool, runtime.Object, error) {
			reads++
			return reads > one, nil, errDown
		})
		equal(t, answerLabel, write(t, plain, pinnedID, authdata.Stamp{Generation: firstStamp}).Code, http.StatusInternalServerError)
		equal(t, passkeyLabel, pinnedPasskeys(t, client), one)
	})
}

func deletePasskey(t *testing.T, userID, credential, body string) int {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, passkeysPath+pathSep+credential, strings.NewReader(body))
	r.Header.Set(constants.HeaderUserID, userID)
	return serve(t, r.WithContext(xauthz.WithIdentity(r.Context(), internal))).Code
}

// A deleted passkey of the pinned account leaves the anchor with it, so what it proved ends there. A delete that is
// refused, another account's delete and an anchor write that fails after the delete change no entry, and the last
// entry stays even when its passkey is deleted by force: an empty anchor would seed from whatever auth stores next.
func TestDeletedPasskeyLeavesTheAnchor(t *testing.T) {
	const kept, gone, foreign = "cred-kept", "cred-gone", "cred-foreign"
	anchor := func(credentials ...string) []telarkconfig.BootstrapPasskey {
		keys := make([]telarkconfig.BootstrapPasskey, none, len(credentials))
		for _, credential := range credentials {
			keys = append(keys, telarkconfig.BootstrapPasskey{CredentialID: credential, PublicKey: "key-" + credential,
				AddedAt: stamp(time.Now().Add(-time.Hour)), AddedBy: telarkconfig.BootstrapAddedBySeed})
		}
		return keys
	}
	cases := []struct {
		name           string
		anchored       []string
		prepare        func(client *dynamicfake.FakeDynamicClient)
		userID, delete string
		body           string
		want           int
		left           []string
		stored         int
	}{
		{"the pinned account's passkey", []string{kept, gone}, nil, pinnedID, gone, deleteBody, http.StatusOK, []string{kept}, one},
		{"its last passkey", []string{gone}, nil, pinnedID, gone, deleteBody, http.StatusBadRequest, []string{gone}, one},
		{"its last passkey, by force", []string{gone}, nil, pinnedID, gone, forceDeleteBody, http.StatusOK, []string{gone}, none},
		{"another account's passkey", []string{kept, gone, foreign}, nil, otherID, foreign, deleteBody, http.StatusOK,
			[]string{kept, gone, foreign}, two},
		{"the anchor can't be written", []string{kept, gone}, func(client *dynamicfake.FakeDynamicClient) {
			failing(client, verbPatch, v1alpha1.TelarkConfigMetadata.Plural)
		}, pinnedID, gone, deleteBody, http.StatusOK, []string{kept, gone}, one},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status := pinned()
			status.Passkeys = anchor(c.anchored...)
			seeds := append(directory(t), configWith(t, status), active(pinnedID, pinnedEmail, true).seed(t),
				active(otherID, otherEmail, false).seed(t), anchorable(t, otherID, foreign, false), anchorable(t, otherID, "cred-second", false))
			for _, credential := range c.anchored {
				if credential != foreign {
					seeds = append(seeds, anchorable(t, pinnedID, credential, false))
				}
			}
			client := installFake(t, seeds...)
			if c.prepare != nil {
				c.prepare(client)
			}
			equal(t, answerLabel, deletePasskey(t, c.userID, c.delete, c.body), c.want)
			equal(t, passkeyLabel, pinnedPasskeys(t, client), c.stored)
			left := make([]string, none, len(c.left))
			for _, key := range storedStatus(t, client).Passkeys {
				left = append(left, key.CredentialID)
			}
			equal(t, anchoredLabel, strings.Join(left, ","), strings.Join(c.left, ","))
		})
	}
}

var errNoKey = errors.New("no anchored key")

func mirrorStatus(t *testing.T, status any) {
	t.Helper()
	config := configWith(t, nil).obj
	config.Object[constants.FieldStatus] = map[string]any{telarkconfig.FieldBootstrap: status}
	store := k8scache.NewStore(k8scache.MetaNamespaceKeyFunc)
	if err := store.Add(config); err != nil {
		t.Fatal(err)
	}
	informers.UseTelarkConfig(store, func() bool { return true })
	t.Cleanup(func() { informers.UseTelarkConfig(nil, nil) })
}

// A proof is checked on the mirrored status, with no call to the API server while it passes. The mirror may trail the
// write that anchored a key, so a refusal, or a mirror that can't be read, is settled by one read of the API server.
func TestProvedConfirmsARefusalAgainstTheAPIServer(t *testing.T) {
	anchoredStatus := map[string]any{"userID": pinnedID, "passkeys": []any{map[string]any{"credentialId": "cred"}}}
	bare := map[string]any{"userID": pinnedID}
	stored := func(anchored bool) *telarkconfig.BootstrapStatus {
		status := pinned()
		if anchored {
			status.Passkeys = []telarkconfig.BootstrapPasskey{{CredentialID: "cred", PublicKey: "key", AddedAt: stamp(time.Now())}}
		}
		return status
	}
	cases := []struct {
		name     string
		mirrored any
		stored   *telarkconfig.BootstrapStatus
		down     bool
		refused  bool
		failed   bool
	}{
		{"the mirror proves it, the API server down", anchoredStatus, stored(false), true, false, false},
		{"the mirror trails the anchoring write", bare, stored(true), false, false, false},
		{"neither holds the key", bare, stored(false), false, true, false},
		{"the mirror can't be read", "garbled", stored(true), false, false, false},
		{"no mirror", nil, stored(true), false, false, false},
		{"a refusal the API server can't confirm", bare, stored(true), true, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client := installFake(t, configWith(t, c.stored))
			if c.mirrored != nil {
				mirrorStatus(t, c.mirrored)
			}
			if c.down {
				failing(client, verbGet, v1alpha1.TelarkConfigMetadata.Plural)
			}
			err := bootstrap.Proved(func(status *telarkconfig.BootstrapStatus) error {
				if len(status.Passkeys) == none {
					return errNoKey
				}
				return nil
			})
			if errors.Is(err, errNoKey) != c.refused || (err != nil) != (c.refused || c.failed) {
				t.Fatalf("proved = %v, want refused %t, failed %t", err, c.refused, c.failed)
			}
		})
	}
}
