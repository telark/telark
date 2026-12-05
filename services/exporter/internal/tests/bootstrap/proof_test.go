package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/metadata/v1alpha1"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	xauthz "github.com/telark/telark/internal/x-ware/authz"
	exporterauthz "github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/constants"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"
)

const (
	approvalBody     = `{"assertion":%s}`
	unsignedApproval = `{"assertion":{}}`
	selfSessionPath  = "/api/v1/auth/sessions/self"
	approverName     = "approver-passkey"
	sessionToken     = "the-session-token"
	otherToken       = "another-session-token"
	stateLabel       = "request state"
	sessionsLabel    = "sessions stored"
	resolvedLabel    = "resolved"
	readLabel        = "read by a service"
)

// Anchors one more passkey of the pinned account, as the exporter would have, and returns its authenticator.
func anchorOne(t *testing.T, client *dynamicfake.FakeDynamicClient) signer {
	t.Helper()
	approver := newSigner(t, approverName)
	status := storedStatus(t, client)
	status.Passkeys = append(status.Passkeys, telarkconfig.BootstrapPasskey{CredentialID: approver.credential,
		PublicKey: approver.publicKey(t), AddedAt: stamp(time.Now()), AddedBy: telarkconfig.BootstrapAddedBySeed})
	setStatus(t, client, status)
	return approver
}

func marshaled(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The pinned account approves id: a passkey anchored for the purpose signs, and auth relays its assertion.
func approveSigned(t *testing.T, client *dynamicfake.FakeDynamicClient, id string, want int) result {
	t.Helper()
	approver := anchorOne(t, client)
	binding := authdata.BindingOf(id, bootstrapeps.ActionApprove)
	assertion := approver.assertion(t, flagPresent|flagVerified, assertCeremony, binding)
	return act(t, id, approve, fmt.Sprintf(approvalBody, marshaled(t, assertion)), want)
}

// The exporter approves on no one's word: whatever doesn't prove that an anchored passkey signed for this request's
// approval, with the user verified, is refused and the request stays pending.
func TestApprovalNeedsAnAnchoredAssertion(t *testing.T) {
	type approval struct {
		signer               signer
		id, action, ceremony string
		flags                byte
	}
	stranger := newSigner(t, strangerName)
	cases := map[string]func(*approval){
		"a passkey outside the anchor signs":      func(a *approval) { a.signer = stranger },
		"another key signs under the anchored id": func(a *approval) { a.signer.priv = stranger.priv },
		"signed for another request":              func(a *approval) { a.id = unknownRequest },
		"signed for a denial":                     func(a *approval) { a.action = bootstrapeps.ActionDeny },
		"no user verification":                    func(a *approval) { a.flags = flagPresent },
		"a registration's signature":              func(a *approval) { a.ceremony = createCeremony },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			client := pinnedDirectory(t, replacement(telarkconfig.BootstrapStatePending, time.Now().Add(-time.Hour)))
			a := approval{signer: anchorOne(t, client), id: requestID, action: bootstrapeps.ActionApprove,
				ceremony: assertCeremony, flags: flagPresent | flagVerified}
			change(&a)
			assertion := a.signer.assertion(t, a.flags, a.ceremony, authdata.BindingOf(a.id, a.action))
			w := serveAs(t, internal, http.MethodPost, requestsPath+pathSep+requestID+pathSep+approve,
				fmt.Sprintf(approvalBody, marshaled(t, assertion)))
			equal(t, answerLabel, w.Code, http.StatusForbidden)
			equal(t, "reason", message(t, w), string(constants.ErrBootstrapApprovalProof))
			equal(t, stateLabel, storedStatus(t, client).Newest().State, telarkconfig.BootstrapStatePending)
		})
	}
	t.Run("no assertion", func(t *testing.T) {
		client := pinnedDirectory(t, replacement(telarkconfig.BootstrapStatePending, time.Now().Add(-time.Hour)))
		anchorOne(t, client)
		act(t, requestID, approve, unsignedApproval, http.StatusForbidden)
		equal(t, stateLabel, storedStatus(t, client).Newest().State, telarkconfig.BootstrapStatePending)
	})
}

// One sign-in of the pinned account as auth sends its session: the session asked for, and what the passkey signed for.
type signIn struct {
	userID, token, createdAt, expiresAt     string
	signer                                  signer
	signedToken, signedCreated, signedUntil string
	ceremony                                string
	flags                                   byte
	proofless                               bool
}

// A sign-in that begins now, signed with the user present only, as a sign-in asks.
func signInWith(s signer) signIn {
	created, until := stamp(time.Now()), stamp(time.Now().Add(sessionTTL))
	return signIn{userID: pinnedID, token: sessionToken, createdAt: created, expiresAt: until, signer: s,
		signedToken: sessionToken, signedCreated: created, signedUntil: until, ceremony: assertCeremony, flags: flagPresent}
}

func (s signIn) spec(t *testing.T) map[string]any {
	t.Helper()
	spec := map[string]any{"sessionToken": s.token, "createdTimestamp": s.createdAt, "expiresTimestamp": s.expiresAt}
	if !s.proofless {
		binding := authdata.BindingOf(authdata.SessionName(s.signedToken), bootstrapeps.ActionSignIn, s.signedCreated, s.signedUntil)
		spec["proof"] = marshaled(t, s.signer.assertion(t, s.flags, s.ceremony, binding))
	}
	return spec
}

func (s signIn) send(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, fmt.Sprintf(sessionsPath, s.userID),
		strings.NewReader(marshaled(t, s.spec(t))))
	r.Header.Set(dataconstants.HeaderAuthGeneration, firstStamp)
	return serve(t, r.WithContext(xauthz.WithIdentity(r.Context(), internal)))
}

// What a service that resolves the session through the exporter is answered.
func selfSession(t *testing.T, token string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, selfSessionPath, http.NoBody)
	r.Header.Set(dataconstants.HeaderSessionToken, token)
	return serve(t, r.WithContext(xauthz.WithIdentity(r.Context(), internal)))
}

// The pinned account's session opens on an anchored passkey's sign-in for it, and is that account's for exactly as
// long as the passkey stays anchored: its removal ends the session for the exporter and for every service.
func TestBootstrapSessionLivesOnItsProof(t *testing.T) {
	client, add := anchoredAccount(t, asStored)
	if w := signInWith(add.signer).send(t); w.Code != http.StatusOK {
		t.Fatalf("session = %d %s", w.Code, w.Body.String())
	}
	equal(t, sessionsLabel, countOf(t, client, v1alpha1.SessionMetadata), one)
	userID, err := exporterauthz.NewResolver().UserIDForToken(sessionToken)
	if err != nil {
		t.Fatalf("resolve = %v", err)
	}
	equal(t, resolvedLabel, userID, pinnedID)
	equal(t, readLabel, selfSession(t, sessionToken).Code, http.StatusOK)

	status := storedStatus(t, client)
	status.Passkeys = nil
	setStatus(t, client, status)
	if _, err := exporterauthz.NewResolver().UserIDForToken(sessionToken); !errors.Is(err, xauthz.ErrSessionExpired) {
		t.Fatalf("resolve once unanchored = %v, want %v", err, xauthz.ErrSessionExpired)
	}
	w := selfSession(t, sessionToken)
	equal(t, "read by a service once unanchored", w.Code, http.StatusGone)
	equal(t, "reason", message(t, w), string(constants.ErrBootstrapSessionProof))
}

// The exporter opens no session of the pinned account on auth's word: whatever doesn't prove that an anchored passkey
// signed in for this very session, moments ago, is refused and nothing is stored.
func TestBootstrapSessionNeedsItsProof(t *testing.T) {
	stranger := newSigner(t, strangerName)
	window := constants.BootstrapCoSignWindow + time.Minute
	cases := map[string]func(*signIn){
		"no proof":                                func(s *signIn) { s.proofless = true },
		"a passkey outside the anchor signs":      func(s *signIn) { s.signer = stranger },
		"another key signs under the anchored id": func(s *signIn) { s.signer.priv = stranger.priv },
		"signed for another session":              func(s *signIn) { s.signedToken = otherToken },
		"signed for another start":                func(s *signIn) { s.signedCreated = stamp(time.Now().Add(-time.Minute)) },
		"signed for another end":                  func(s *signIn) { s.signedUntil = stamp(time.Now().Add(time.Minute)) },
		"no user presence":                        func(s *signIn) { s.flags = flagVerified },
		"a registration's signature":              func(s *signIn) { s.ceremony = createCeremony },
		"a sign-in from too long ago": func(s *signIn) {
			s.createdAt = stamp(time.Now().Add(-window))
			s.signedCreated = s.createdAt
		},
		"a sign-in too far ahead": func(s *signIn) {
			s.createdAt = stamp(time.Now().Add(window))
			s.signedCreated = s.createdAt
		},
		"a start that is no time": func(s *signIn) { s.createdAt, s.signedCreated = "yesterday", "yesterday" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			client, add := anchoredAccount(t, asStored)
			attempt := signInWith(add.signer)
			change(&attempt)
			w := attempt.send(t)
			equal(t, answerLabel, w.Code, http.StatusForbidden)
			equal(t, "reason", message(t, w), string(constants.ErrBootstrapSessionProof))
			equal(t, sessionsLabel, countOf(t, client, v1alpha1.SessionMetadata), none)
		})
	}
}

// A Session written past the exporter for the pinned account resolves to nobody, while any other account's resolves
// as before: only the pinned one needs a proof.
func TestForgedBootstrapSessionResolvesToNobody(t *testing.T) {
	forged := func(userID, token string) seed {
		return cr(t, v1alpha1.SessionMetadata, authdata.SessionName(token), map[string]any{constants.UserIDParam: userID,
			"createdTimestamp": stamp(time.Now()), "expiresTimestamp": stamp(time.Now().Add(sessionTTL))})
	}
	client, _ := anchoredAccount(t, asStored)
	create(t, client, forged(pinnedID, sessionToken))
	create(t, client, forged(otherID, otherToken))
	resolver := exporterauthz.NewResolver()
	if _, err := resolver.UserIDForToken(sessionToken); !errors.Is(err, xauthz.ErrSessionExpired) {
		t.Fatalf("resolve = %v, want %v", err, xauthz.ErrSessionExpired)
	}
	equal(t, readLabel, selfSession(t, sessionToken).Code, http.StatusGone)
	userID, err := resolver.UserIDForToken(otherToken)
	if err != nil {
		t.Fatalf("resolve of another account = %v", err)
	}
	equal(t, resolvedLabel, userID, otherID)
	equal(t, "another account, read by a service", selfSession(t, otherToken).Code, http.StatusOK)
}

// A bootstrap status that can't be read proves nothing: no session opens, and one that exists answers as an outage,
// never as the session's end, so nobody is signed out by a failing API server.
func TestUnreadableStatusProvesNoSession(t *testing.T) {
	client, add := anchoredAccount(t, asStored)
	attempt := signInWith(add.signer)
	if w := attempt.send(t); w.Code != http.StatusOK {
		t.Fatalf("session = %d %s", w.Code, w.Body.String())
	}
	failing(client, verbGet, v1alpha1.TelarkConfigMetadata.Plural)
	_, err := exporterauthz.NewResolver().UserIDForToken(sessionToken)
	if err == nil || errors.Is(err, xauthz.ErrSessionExpired) {
		t.Fatalf("resolve = %v, want an outage", err)
	}
	equal(t, readLabel, selfSession(t, sessionToken).Code, http.StatusInternalServerError)
	attempt.token, attempt.signedToken = otherToken, otherToken
	equal(t, "a new session", attempt.send(t).Code, http.StatusInternalServerError)
	equal(t, sessionsLabel, countOf(t, client, v1alpha1.SessionMetadata), one)
}

// The fence reads the status first and the proof is checked on a read of its own: when that one fails, no session
// opens either.
func TestProofReadFailureOpensNoSession(t *testing.T) {
	client, add := anchoredAccount(t, asStored)
	reads := none
	client.PrependReactor(verbGet, v1alpha1.TelarkConfigMetadata.Plural, func(k8stesting.Action) (bool, runtime.Object, error) {
		reads++
		return reads > one, nil, errDown
	})
	equal(t, answerLabel, signInWith(add.signer).send(t).Code, http.StatusInternalServerError)
	equal(t, sessionsLabel, countOf(t, client, v1alpha1.SessionMetadata), none)
}

func sessionsOf(t *testing.T, client *dynamicfake.FakeDynamicClient, userID string) int {
	t.Helper()
	md := v1alpha1.SessionMetadata
	list, err := client.Resource(gvrOf(md)).Namespace(md.Namespace).List(t.Context(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	owned := func(item unstructured.Unstructured) bool {
		owner, _, _ := unstructured.NestedString(item.Object, constants.SpecField, constants.UserIDParam)
		return owner == userID
	}
	return len(slices.DeleteFunc(list.Items, func(item unstructured.Unstructured) bool { return !owned(item) }))
}

// The sessions a replacement's target had carry no proof by its anchor, so they end when the pin moves to it, and a
// move that can't end them reports the failure.
func TestReplacementEndsTheTargetsSessions(t *testing.T) {
	for name, purged := range map[string]bool{"the sessions go": true, "the sessions can't be listed": false} {
		t.Run(name, func(t *testing.T) {
			client := installFake(t, append(directory(t), configWith(t, pinned()),
				active(pinnedID, pinnedEmail, true, adminRoleID).seed(t), passkey(t, pinnedID, time.Now().Add(-time.Hour)),
				active(otherID, otherEmail, false, adminRoleID).seed(t), session(t, otherID), session(t, adminID))...)
			opened := open(t, otherEmail, http.StatusOK)
			approveSigned(t, client, opened.Request.ID, http.StatusOK)
			if !purged {
				failing(client, verbList, v1alpha1.SessionMetadata.Plural)
				act(t, opened.Request.ID, complete, completeOnce, http.StatusInternalServerError)
				equal(t, pinnedLabel, storedStatus(t, client).UserID, otherID)
				return
			}
			act(t, opened.Request.ID, complete, completeOnce, http.StatusOK)
			equal(t, pinnedLabel, storedStatus(t, client).UserID, otherID)
			equal(t, "the target's sessions", sessionsOf(t, client, otherID), none)
			equal(t, "another account's sessions", sessionsOf(t, client, adminID), one)
		})
	}
}
