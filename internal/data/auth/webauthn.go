package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/fxamacker/cbor/v2"
	"github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/data/errors"
)

// Passkeys stored before 0.1.2 can carry the extension outputs that followed the key in
// authData; the library rejects trailing bytes, so only the key is kept.
func COSEKeyOnly(data []byte) ([]byte, error) {
	var key cbor.RawMessage
	if _, err := cbor.UnmarshalFirst(data, &key); err != nil {
		return nil, fmt.Errorf(string(errors.ErrUnmarshalCBOR), err)
	}
	return key, nil
}

// What a passkey holder signs for: the request or credential the action is on, the action, and whatever else the
// action pins down. No part holds the separator, so two different lists never give one binding.
func BindingOf(id, action string, bound ...string) [sha256.Size]byte {
	parts := append([]string{constants.ChallengeBindingLabel, id, action}, bound...)
	return sha256.Sum256([]byte(strings.Join(parts, constants.ChallengeBindingSeparator)))
}

// A fresh challenge that ends in binding, which Bound finds again in what the authenticator signed.
func ChallengeFor(binding [sha256.Size]byte) []byte {
	challenge := make([]byte, constants.ChallengeRandomBytes, constants.ChallengeRandomBytes+sha256.Size)
	// crypto/rand never returns an error: it stops the process when the system has no randomness.
	_, _ = rand.Read(challenge)
	return append(challenge, binding[:]...)
}

// Whether the challenge an authenticator signed, as its client data names it, ends in binding.
func Bound(challenge string, binding [sha256.Size]byte) bool {
	decoded, err := base64.RawURLEncoding.DecodeString(challenge)
	return err == nil && len(decoded) == constants.ChallengeRandomBytes+sha256.Size &&
		hmac.Equal(decoded[constants.ChallengeRandomBytes:], binding[:])
}
