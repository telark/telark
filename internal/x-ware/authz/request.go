package authz

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

// SignRequest ties a service call to its method, target and body for RequestSignatureWindow, for a receiver that can't
// review ServiceAccount tokens. ok is false without a key.
func SignRequest(key, method, target string, body []byte, at time.Time) (signature string, ok bool) {
	return SignRedisEntry(key, requestBinding(method, target, body), strconv.FormatInt(at.Unix(), decimal))
}

func VerifyRequest(key, method, target string, body []byte, signature string, now time.Time) bool {
	payload, ok := VerifyRedisEntry(key, requestBinding(method, target, body), signature)
	if !ok {
		return false
	}
	at, err := strconv.ParseInt(payload, decimal, int64Bits)
	return err == nil && now.Sub(time.Unix(at, 0)).Abs() <= RequestSignatureWindow
}

func requestBinding(method, target string, body []byte) string {
	digest := sha256.Sum256(body)
	return requestLabel + method + requestSeparator + target + requestSeparator + hex.EncodeToString(digest[:])
}
