package authz

import (
	"testing"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/x-ware/authz"
)

const (
	signedBinding  = "auth:passkey:invite:digest"
	signedPayload  = `{"scopes":{"settings":"owner"},"rules":{}}`
	signingKey     = "test-signing-key"
	signFailed     = "SignRedisEntry failed with a key present"
	tamperedSuffix = "x"
)

func TestSignedEntryRoundTrips(t *testing.T) {
	signed, ok := authz.SignRedisEntry(signingKey, signedBinding, signedPayload)
	if !ok {
		t.Fatal(signFailed)
	}

	payload, ok := authz.VerifyRedisEntry(signingKey, signedBinding, signed)
	if !ok {
		t.Fatal("a freshly signed entry failed verification")
	}
	if payload != signedPayload {
		t.Errorf("payload = %q, want %q", payload, signedPayload)
	}
}

func TestTamperedEntryIsRejected(t *testing.T) {
	signed, ok := authz.SignRedisEntry(signingKey, signedBinding, signedPayload)
	if !ok {
		t.Fatal(signFailed)
	}

	if _, ok := authz.VerifyRedisEntry(signingKey, signedBinding, signed+tamperedSuffix); ok {
		t.Error("a tampered entry was accepted")
	}
}

// A signature is bound to the key it was issued for, so an entry cannot be
// lifted from one key to another.
func TestSignatureIsBoundToTheKey(t *testing.T) {
	signed, ok := authz.SignRedisEntry(signingKey, signedBinding, signedPayload)
	if !ok {
		t.Fatal(signFailed)
	}

	if _, ok := authz.VerifyRedisEntry(signingKey, signedBinding+tamperedSuffix, signed); ok {
		t.Error("an entry signed for one key verified for another")
	}
}

// Each signer has its own key, so one signer's key verifies nothing another signed.
func TestSignatureIsBoundToTheSigner(t *testing.T) {
	signed, ok := authz.SignRedisEntry(signingKey, signedBinding, signedPayload)
	if !ok {
		t.Fatal(signFailed)
	}

	if _, ok := authz.VerifyRedisEntry(signingKey+tamperedSuffix, signedBinding, signed); ok {
		t.Error("an entry signed with one signer's key verified with another's")
	}
}

// With no signing key there is nothing to verify against, so an entry must be
// treated as untrusted rather than trusted blindly.
func TestUnsignableEntriesAreNotTrusted(t *testing.T) {
	signed, ok := authz.SignRedisEntry(signingKey, signedBinding, signedPayload)
	if !ok {
		t.Fatal(signFailed)
	}

	for _, blank := range []string{dataconstants.EmptyString, " \n"} {
		if _, ok := authz.SignRedisEntry(blank, signedBinding, signedPayload); ok {
			t.Errorf("signing succeeded with the key %q", blank)
		}
		if _, ok := authz.VerifyRedisEntry(blank, signedBinding, signedPayload); ok {
			t.Errorf("verification succeeded with the key %q", blank)
		}
		if _, ok := authz.VerifyRedisEntry(blank, signedBinding, signed); ok {
			t.Errorf("a signed entry verified with the key %q", blank)
		}
	}
}
