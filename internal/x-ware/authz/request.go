package authz

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"strconv"
	"strings"
	"time"
)

// SignRequest ties a service call to its method, target and body for RequestSignatureWindow, for a receiver that can't
// review ServiceAccount tokens. Its nonce keeps two equal calls of one second apart. ok is false without a key.
func SignRequest(key, method, target string, body []byte, at time.Time) (signature string, ok bool) {
	return SignRedisEntry(key, requestBinding(method, target, body), strconv.FormatInt(at.Unix(), decimal)+nonceSeparator+rand.Text())
}

func NewRequestVerifier(key string) *RequestVerifier {
	return &RequestVerifier{key: key, seen: map[string]time.Time{}}
}

// Verify takes a signed request once: the same signature again is a replay.
func (v *RequestVerifier) Verify(method, target string, body []byte, signature string, now time.Time) bool {
	payload, ok := VerifyRedisEntry(v.key, requestBinding(method, target, body), signature)
	if !ok {
		return false
	}
	seconds, _, _ := strings.Cut(payload, nonceSeparator)
	at, err := strconv.ParseInt(seconds, decimal, int64Bits)
	signed := time.Unix(at, noNanoseconds)
	return err == nil && now.Sub(signed).Abs() <= RequestSignatureWindow && v.first(payload, signed.Add(RequestSignatureWindow), now)
}

// first refuses everything while the set is full of signatures that could still be replayed.
func (v *RequestVerifier) first(payload string, expires, now time.Time) bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.seen) >= RequestSeenCap {
		maps.DeleteFunc(v.seen, func(_ string, until time.Time) bool { return now.After(until) })
	}
	if _, replayed := v.seen[payload]; replayed || len(v.seen) >= RequestSeenCap {
		return false
	}
	v.seen[payload] = expires
	return true
}

func requestBinding(method, target string, body []byte) string {
	digest := sha256.Sum256(body)
	return requestLabel + method + requestSeparator + target + requestSeparator + hex.EncodeToString(digest[:])
}
