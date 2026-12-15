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

func TestRequestSignatureCoversTheWholeCall(t *testing.T) {
	const signer, method, target = "signer-key", "POST", "/api/v1/scans?x=1"
	body, now := []byte(`{"a":1}`), time.Unix(signedAt, none)
	signature, ok := xauthz.SignRequest(signer, method, target, body, now)
	if !ok || !xauthz.VerifyRequest(signer, method, target, body, signature, now.Add(time.Minute)) {
		t.Fatal("a fresh signature was refused")
	}
	if _, ok := xauthz.SignRequest("", method, target, body, now); ok {
		t.Fatal("signed without a key")
	}
	odd, _ := xauthz.SignRedisEntry(signer, "request POST /x", "soon")
	refused := map[string]bool{
		"another key":    xauthz.VerifyRequest("other", method, target, body, signature, now),
		"no key":         xauthz.VerifyRequest("", method, target, body, signature, now),
		"another method": xauthz.VerifyRequest(signer, "GET", target, body, signature, now),
		"another target": xauthz.VerifyRequest(signer, method, "/api/v1/scans", body, signature, now),
		"another body":   xauthz.VerifyRequest(signer, method, target, nil, signature, now),
		"too late":       xauthz.VerifyRequest(signer, method, target, body, signature, now.Add(xauthz.RequestSignatureWindow+time.Second)),
		"too early":      xauthz.VerifyRequest(signer, method, target, body, signature, now.Add(-xauthz.RequestSignatureWindow-time.Second)),
		"a redis entry":  xauthz.VerifyRequest(signer, method, target, body, odd, now),
	}
	for name, accepted := range refused {
		if accepted {
			t.Errorf("%s was accepted", name)
		}
	}
}
