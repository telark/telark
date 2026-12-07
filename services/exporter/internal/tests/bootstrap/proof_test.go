package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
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
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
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
	deviceListPath   = "/api/v1/auth/sessions?user="
	approverName     = "approver-passkey"
	sessionToken     = "the-session-token"
	otherToken       = "another-session-token"
	stateLabel       = "request state"
	sessionsLabel    = "sessions stored"
	resolvedLabel    = "resolved"
	readLabel        = "read by a service"
	sessionAnswer    = "session = %d %s"
	testExpiryHours  = 8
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
		t.Fatalf(sessionAnswer, w.Code, w.Body.String())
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
		t.Fatalf(sessionAnswer, w.Code, w.Body.String())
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

// The session that a sign-in asks for, as the exporter decodes it from the stored object.
func (s signIn) session(t *testing.T) *authdata.Session {
	t.Helper()
	proof, _, _ := unstructured.NestedString(s.spec(t), constants.FieldSessionProof)
	return &authdata.Session{UserID: s.userID, CreatedTimestamp: s.createdAt, ExpiresTimestamp: s.expiresAt, Proof: proof}
}

func (s signIn) prove(t *testing.T) error {
	t.Helper()
	return bootstrap.ProveSession(authdata.SessionName(s.token), s.session(t))
}

func (s signIn) open(t *testing.T) error {
	t.Helper()
	return bootstrap.OpenSession(authdata.SessionName(s.token), s.session(t))
}

// The configured session expiry for the test, back to the environment's after it.
func withSessionExpiry(t *testing.T, hours string) {
	t.Helper()
	t.Cleanup(func() { _ = envmanager.InitSessionExpiry() })
	t.Setenv(constants.SessionExpiryEnv, hours)
	if err := envmanager.InitSessionExpiry(); err != nil {
		t.Fatal(err)
	}
}

// Empty means 24 hours, auth's default; anything but a whole number of hours, at least 1, stops the exporter and
// names the variable.
func TestSessionExpiryFromTheEnvironment(t *testing.T) {
	t.Cleanup(func() { _ = envmanager.InitSessionExpiry() })
	cases := []struct {
		value string
		want  time.Duration
		fails bool
	}{
		{constants.EmptyString, constants.DefaultSessionExpiryHours * time.Hour, false},
		{strconv.Itoa(testExpiryHours), testExpiryHours * time.Hour, false},
		{"0", none, true},
		{"-1", none, true},
		{"1.5", none, true},
		{"x", none, true},
	}
	for _, c := range cases {
		t.Run(c.value, func(t *testing.T) {
			t.Setenv(constants.SessionExpiryEnv, c.value)
			err := envmanager.InitSessionExpiry()
			if c.fails {
				if err == nil {
					t.Fatal("no refusal")
				}
				equal(t, "refusal", err.Error(), fmt.Sprintf(string(constants.ErrSessionExpiryInvalid), constants.SessionExpiryEnv, c.value))
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "expiry", envmanager.GetSessionExpiry(), c.want)
		})
	}
}

// A pinned session's times are held to what auth makes, even under a valid proof: an end at most the configured
// expiry after a start, and a start that isn't ahead of the exporter's clock. Both the create and every resolve check.
func TestBootstrapSessionTimesAreBounded(t *testing.T) {
	expiry := testExpiryHours * time.Hour
	signedFor := func(created, expires string) func(*signIn) {
		return func(s *signIn) {
			s.createdAt, s.signedCreated, s.expiresAt, s.signedUntil = created, created, expires, expires
		}
	}
	now := time.Now()
	start := stamp(now)
	ahead := now.Add(10 * time.Minute)
	soon := now.Add(constants.BootstrapCoSignWindow / 2)
	cases := []struct {
		name            string
		change          func(*signIn)
		opens, resolves bool
	}{
		{"the configured expiry", signedFor(start, stamp(now.Add(expiry))), true, true},
		{"a second past it", signedFor(start, stamp(now.Add(expiry+time.Second))), false, false},
		{"no end", signedFor(start, constants.EmptyString), false, false},
		{"an end that is no time", signedFor(start, "tomorrow"), false, false},
		{"no start", signedFor(constants.EmptyString, stamp(now.Add(time.Hour))), false, false},
		{"a start that is no time", signedFor("today", stamp(now.Add(time.Hour))), false, false},
		{"an end at the start", signedFor(start, start), false, false},
		{"an end before the start", signedFor(start, stamp(now.Add(-time.Hour))), false, false},
		{"a start ahead of the clock", signedFor(stamp(ahead), stamp(ahead.Add(time.Hour))), false, false},
		{"a start ahead within the clocks' allowance", signedFor(stamp(soon), stamp(soon.Add(expiry))), true, true},
		{"an end centuries away", signedFor(start, "9999-12-31T23:59:59Z"), false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			withSessionExpiry(t, strconv.Itoa(testExpiryHours))
			_, add := anchoredAccount(t, asStored)
			attempt := signInWith(add.signer)
			c.change(&attempt)
			if err := attempt.open(t); (err == nil) != c.opens || err != nil && !errors.Is(err, bootstrap.ErrSessionProof) {
				t.Fatalf("open = %v, want opened %t", err, c.opens)
			}
			if err := attempt.prove(t); (err == nil) != c.resolves || err != nil && !errors.Is(err, bootstrap.ErrSessionProof) {
				t.Fatalf("prove = %v, want proven %t", err, c.resolves)
			}
		})
	}
}

// The bound is the pinned account's alone: another account's session stays on auth's word, end or none.
func TestOtherSessionTimesAreUnbounded(t *testing.T) {
	anchoredAccount(t, asStored)
	attempt := signIn{userID: otherID, token: otherToken, createdAt: stamp(time.Now()), proofless: true}
	if err := attempt.open(t); err != nil {
		t.Fatalf("open = %v", err)
	}
	if err := attempt.prove(t); err != nil {
		t.Fatalf("prove = %v", err)
	}
}

// Counts the reads of the TelarkConfig the fake API server answers.
func countReads(client *dynamicfake.FakeDynamicClient) *int {
	reads := new(int)
	client.PrependReactor(verbGet, v1alpha1.TelarkConfigMetadata.Plural, func(k8stesting.Action) (bool, runtime.Object, error) {
		*reads++
		return false, nil, nil
	})
	return reads
}

func asMap(t *testing.T, status *telarkconfig.BootstrapStatus) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(marshaled(t, status)), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The mirror decides nothing about the pinned account's sessions: they are proven on the API server's status, so a
// passkey taken out of the anchor ends its session at the next request even while the mirror still holds it. Only a
// proofless session of an account the synced mirror doesn't pin is taken without an API server read.
func TestPinnedSessionsAreProvenOnTheAPIServer(t *testing.T) {
	type mirror func(*testing.T, *telarkconfig.BootstrapStatus)
	stored := func(synced bool) mirror {
		return func(t *testing.T, status *telarkconfig.BootstrapStatus) { mirrorStatus(t, asMap(t, status), synced) }
	}
	holding := func(status any) mirror {
		return func(t *testing.T, _ *telarkconfig.BootstrapStatus) { mirrorStatus(t, status, true) }
	}
	cases := []struct {
		name            string
		userID          string
		proofless       bool
		mirror          mirror
		unanchor, down  bool
		reads           int
		refused, failed bool
	}{
		{name: "the mirror anchors it, the API server no longer does", userID: pinnedID, mirror: stored(true),
			unanchor: true, reads: one, refused: true},
		{name: "both anchor it", userID: pinnedID, mirror: stored(true), reads: one},
		{name: "the pinned account without a proof", userID: pinnedID, proofless: true, mirror: stored(true), reads: one,
			refused: true},
		{name: "another account without a proof", userID: otherID, proofless: true, mirror: stored(true)},
		{name: "a mirror that pins nobody", userID: pinnedID, proofless: true, mirror: holding(map[string]any{})},
		{name: "another account with a proof", userID: otherID, mirror: stored(true), reads: one},
		{name: "no mirror", userID: otherID, proofless: true, reads: one},
		{name: "a mirror not synced", userID: otherID, proofless: true, mirror: stored(false), reads: one},
		{name: "a mirror that can't be read", userID: otherID, proofless: true, mirror: holding("garbled"), reads: one},
		{name: "an API server that can't be read", userID: pinnedID, mirror: stored(true), down: true, reads: one,
			failed: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			client, add := anchoredAccount(t, asStored)
			attempt := signInWith(add.signer)
			attempt.userID, attempt.proofless = c.userID, c.proofless
			if c.mirror != nil {
				c.mirror(t, storedStatus(t, client))
			}
			if c.unanchor {
				status := storedStatus(t, client)
				status.Passkeys = nil
				setStatus(t, client, status)
			}
			if c.down {
				failing(client, verbGet, v1alpha1.TelarkConfigMetadata.Plural)
			}
			reads := countReads(client)
			err := attempt.prove(t)
			equal(t, "API server reads", *reads, c.reads)
			equal(t, "refused", errors.Is(err, bootstrap.ErrSessionProof), c.refused)
			equal(t, "failed", err != nil && !c.refused, c.failed)
		})
	}
}

// A session the API server's status no longer proves ends for every service at once, while the mirror still trails
// the unanchoring, and a status that can't be read stays an outage.
func TestUnanchoredSessionEndsBeforeTheMirrorCatchesUp(t *testing.T) {
	client, add := anchoredAccount(t, asStored)
	if w := signInWith(add.signer).send(t); w.Code != http.StatusOK {
		t.Fatalf(sessionAnswer, w.Code, w.Body.String())
	}
	mirrorStatus(t, asMap(t, storedStatus(t, client)), true)
	status := storedStatus(t, client)
	status.Passkeys = nil
	setStatus(t, client, status)
	if _, err := exporterauthz.NewResolver().UserIDForToken(sessionToken); !errors.Is(err, xauthz.ErrSessionExpired) {
		t.Fatalf("resolve = %v, want %v", err, xauthz.ErrSessionExpired)
	}
	equal(t, readLabel, selfSession(t, sessionToken).Code, http.StatusGone)
	failing(client, verbGet, v1alpha1.TelarkConfigMetadata.Plural)
	if _, err := exporterauthz.NewResolver().UserIDForToken(sessionToken); err == nil || errors.Is(err, xauthz.ErrSessionExpired) {
		t.Fatalf("resolve = %v, want an outage", err)
	}
}

// What a session read answers in data: one session, or the device list's items.
func dataOf(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var envelope struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope.Data
}

func hasProof(record any) bool {
	fields, ok := record.(map[string]any)
	_, found := fields[constants.FieldSessionProof]
	return ok && found
}

// The sign-in's assertion proves a session to the exporter alone: neither a session read nor the device list hands it
// out, while the stored session keeps it and goes on resolving. A session without one reads as before.
func TestSessionReadsLeaveOutTheProof(t *testing.T) {
	client, add := anchoredAccount(t, asStored)
	if w := signInWith(add.signer).send(t); w.Code != http.StatusOK {
		t.Fatalf(sessionAnswer, w.Code, w.Body.String())
	}
	create(t, client, cr(t, v1alpha1.SessionMetadata, authdata.SessionName(otherToken), map[string]any{
		constants.UserIDParam: otherID, "createdTimestamp": stamp(time.Now()), "expiresTimestamp": stamp(time.Now().Add(sessionTTL))}))

	w := selfSession(t, sessionToken)
	equal(t, readLabel, w.Code, http.StatusOK)
	equal(t, "proof in the session read", hasProof(dataOf(t, w)), false)

	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, deviceListPath+pinnedID, http.NoBody)
	w = serve(t, r.WithContext(xauthz.WithIdentity(r.Context(), internal)))
	equal(t, "device list", w.Code, http.StatusOK)
	items, ok := dataOf(t, w)[constants.FieldItems].([]any)
	if !ok {
		t.Fatalf("device list items = %v", dataOf(t, w)[constants.FieldItems])
	}
	equal(t, "devices", len(items), one)
	equal(t, "proof in the device list", slices.ContainsFunc(items, hasProof), false)

	md := v1alpha1.SessionMetadata
	stored, err := client.Resource(gvrOf(md)).Namespace(md.Namespace).Get(t.Context(), authdata.SessionName(sessionToken), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	proof, _, _ := unstructured.NestedString(stored.Object, constants.SpecField, constants.FieldSessionProof)
	equal(t, "proof kept on the stored session", proof != constants.EmptyString, true)
	userID, err := exporterauthz.NewResolver().UserIDForToken(sessionToken)
	if err != nil {
		t.Fatalf("resolve after the list = %v", err)
	}
	equal(t, resolvedLabel, userID, pinnedID)

	w = selfSession(t, otherToken)
	equal(t, "a session without a proof", w.Code, http.StatusOK)
	equal(t, "its owner", dataOf(t, w)[constants.UserIDParam], any(otherID))
}
