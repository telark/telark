package auth

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/constants"
)

const (
	requestID  = "0123456789abcdef"
	approve    = "approve"
	deny       = "deny"
	addPasskey = "add-passkey"
	publicKey  = "pQECAyYgASFYIA"
	issuedAt   = "2026-01-01T00:00:00Z"
	laterIssue = "2026-01-01T00:00:01Z"
)

// An empty CBOR map and one more byte, as extension outputs follow a key in authData.
var extension = []byte{0xa0, 0x01}

func challengeFor(binding [sha256.Size]byte, random int) string {
	return base64.RawURLEncoding.EncodeToString(append(make([]byte, random), binding[:]...))
}

// The binding is the SHA-256 of the label and every part, NUL-joined: the wire format auth and the exporter share,
// so it is spelled out here and a change to it fails.
func TestBindingOfJoinsEveryPartUnderTheLabel(t *testing.T) {
	want := sha256.Sum256([]byte("telark-bootstrap-request-v1\x00" + requestID + "\x00" + addPasskey + "\x00" + publicKey + "\x00" + issuedAt))
	if got := auth.BindingOf(requestID, addPasskey, publicKey, issuedAt); got != want {
		t.Fatalf("binding = %s, want %s", hex.EncodeToString(got[:]), hex.EncodeToString(want[:]))
	}
	bindings := [][sha256.Size]byte{
		auth.BindingOf(requestID, approve), auth.BindingOf(requestID, deny), auth.BindingOf(approve, requestID),
		auth.BindingOf(requestID, addPasskey, publicKey, issuedAt), auth.BindingOf(requestID, addPasskey, publicKey, laterIssue),
		auth.BindingOf(requestID, addPasskey, issuedAt, publicKey), auth.BindingOf(requestID, addPasskey, publicKey),
	}
	for i, binding := range bindings {
		if slices.Index(bindings, binding) != i {
			t.Errorf("binding %d equals an earlier one", i)
		}
	}
}

// A challenge is bound only when it is the random part followed by exactly this binding.
func TestBoundNeedsTheBindingAfterTheRandomPart(t *testing.T) {
	binding, other := auth.BindingOf(requestID, approve), auth.BindingOf(requestID, deny)
	cases := []struct {
		name      string
		challenge string
		want      bool
	}{
		{"bound", challengeFor(binding, constants.ChallengeRandomBytes), true},
		{"another binding", challengeFor(other, constants.ChallengeRandomBytes), false},
		{"a shorter random part", challengeFor(binding, constants.ChallengeRandomBytes-constants.SingleItem), false},
		{"a longer random part", challengeFor(binding, constants.ChallengeRandomBytes+constants.SingleItem), false},
		{"the binding alone", challengeFor(binding, constants.DefaultInitValue), false},
		{"not base64url", "+/+/", false},
		{"empty", constants.EmptyString, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := auth.Bound(c.challenge, binding); got != c.want {
				t.Fatalf("bound = %t, want %t", got, c.want)
			}
		})
	}
}

// A key stored with the extension outputs that followed it in authData is cut back to the key alone.
func TestCOSEKeyOnlyDropsWhatFollowsTheKey(t *testing.T) {
	key, err := cbor.Marshal(map[int]int{1: 2, 3: -7})
	if err != nil {
		t.Fatal(err)
	}
	for name, stored := range map[string][]byte{"the key alone": key, "the key and extension bytes": append(bytes.Clone(key), extension...)} {
		t.Run(name, func(t *testing.T) {
			got, err := auth.COSEKeyOnly(stored)
			if err != nil || !bytes.Equal(got, key) {
				t.Fatalf("key = %x, %v, want %x", got, err, key)
			}
		})
	}
	if _, err := auth.COSEKeyOnly(nil); err == nil || err.Error() != "failed to unmarshal CBOR: EOF" {
		t.Fatalf("no bytes = %v, want the CBOR failure", err)
	}
}
