package authz

import (
	"testing"
	"time"

	xauthz "github.com/telark/telark/internal/x-ware/authz"
)

const (
	none     = 0
	signedAt = 1_800_000_000
)

func verify(key, method, target string, body []byte, signature string, now time.Time) bool {
	return xauthz.NewRequestVerifier(key).Verify(method, target, body, signature, now)
}

func TestRequestSignatureCoversTheWholeCall(t *testing.T) {
	const signer, method, target = "signer-key", "POST", "/api/v1/scans?x=1"
	body, now := []byte(`{"a":1}`), time.Unix(signedAt, none)
	signature, ok := xauthz.SignRequest(signer, method, target, body, now)
	if !ok || !verify(signer, method, target, body, signature, now.Add(time.Minute)) {
		t.Fatal("a fresh signature was refused")
	}
	if _, ok := xauthz.SignRequest("", method, target, body, now); ok {
		t.Fatal("signed without a key")
	}
	odd, _ := xauthz.SignRedisEntry(signer, "request POST /x", "soon")
	refused := map[string]bool{
		"another key":    verify("other", method, target, body, signature, now),
		"no key":         verify("", method, target, body, signature, now),
		"another method": verify(signer, "GET", target, body, signature, now),
		"another target": verify(signer, method, "/api/v1/scans", body, signature, now),
		"another body":   verify(signer, method, target, nil, signature, now),
		"too late":       verify(signer, method, target, body, signature, now.Add(xauthz.RequestSignatureWindow+time.Second)),
		"too early":      verify(signer, method, target, body, signature, now.Add(-xauthz.RequestSignatureWindow-time.Second)),
		"a redis entry":  verify(signer, method, target, body, odd, now),
	}
	for name, accepted := range refused {
		if accepted {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestASignedRequestIsTakenOnce(t *testing.T) {
	const signer, method, target = "signer-key", "GET", "/api/v1/pulls"
	now := time.Unix(signedAt, none)
	sign := func(at time.Time) string {
		signature, _ := xauthz.SignRequest(signer, method, target, nil, at)
		return signature
	}
	verifier := xauthz.NewRequestVerifier(signer)
	taken := func(signature string, at time.Time) bool { return verifier.Verify(method, target, nil, signature, at) }
	signature, equal := sign(now), sign(now)
	if !taken(signature, now) || !taken(equal, now) {
		t.Fatal("two equal calls of one second were not both taken")
	}
	for _, at := range []time.Time{now, now.Add(xauthz.RequestSignatureWindow)} {
		if taken(signature, at) {
			t.Fatalf("a replay was taken %s later", at.Sub(now))
		}
	}
}

func TestSeenSignaturesAreBounded(t *testing.T) {
	const signer, method, target = "signer-key", "GET", "/api/v1/pulls"
	now := time.Unix(signedAt, none)
	verifier := xauthz.NewRequestVerifier(signer)
	call := func(at time.Time) bool {
		signature, _ := xauthz.SignRequest(signer, method, target, nil, at)
		return verifier.Verify(method, target, nil, signature, at)
	}
	for i := range xauthz.RequestSeenCap {
		if !call(now) {
			t.Fatalf("call %d was refused", i)
		}
	}
	if call(now) || call(now.Add(xauthz.RequestSignatureWindow)) {
		t.Fatal("a full set took another call while its signatures could be replayed")
	}
	if !call(now.Add(xauthz.RequestSignatureWindow + time.Second)) {
		t.Fatal("expired signatures still fill the set")
	}
}
