package shared

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	requestutils "github.com/telark/telark/internal/rest/utils/request"
	"github.com/telark/telark/services/auth/internal/constants"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
)

const (
	randomBytesLen = 16
	testPath       = "/"
	// The UI tells refusals apart by this key, so it is pinned.
	refusalCodeKey = "code"
	refusalCode    = "enroll_link_recovery"
	zeroWidthSpace = 0x200B
	localPartChar  = "l"
)

// The login flow keys accounts on a real address: a bare one of at most 254 characters, returned trimmed. The
// display-name forms net/mail accepts and hidden characters are refused.
func TestValidateEmail(t *testing.T) {
	emailDomain := "@example.com"
	atLimit := strings.Repeat(localPartChar, constants.EmailMaxLen-len(emailDomain)) + emailDomain
	cases := []struct {
		email   string
		want    string
		wantErr bool
	}{
		{"a@b.com", "a@b.com", false},
		{" test@example.com\t", "test@example.com", false},
		{atLimit[constants.DefaultIncrementValue:], atLimit[constants.DefaultIncrementValue:], false},
		{atLimit, atLimit, false},
		{atLimit[:constants.DefaultIncrementValue] + atLimit, constants.EmptyString, true},
		{constants.EmptyString, constants.EmptyString, true},
		{"   ", constants.EmptyString, true},
		{"not-an-email", constants.EmptyString, true},
		{"Name <test@example.com>", constants.EmptyString, true},
		{"<test@example.com>", constants.EmptyString, true},
		{"test@example.com (comment)", constants.EmptyString, true},
		{"te" + string(rune(zeroWidthSpace)) + "st@example.com", constants.EmptyString, true},
	}
	for _, c := range cases {
		got, err := shared.ValidateEmail(c.email)
		if (err != nil) != c.wantErr || got != c.want {
			t.Fatalf("ValidateEmail(%q) = (%q, %v), want (%q, error %v)", c.email, got, err, c.want, c.wantErr)
		}
	}
}

// Session tokens are unique per call; the random helpers round-trip cleanly
// through base64url.
func TestTokenHelpers(t *testing.T) {
	a, _ := shared.GenerateSessionToken()
	b, _ := shared.GenerateSessionToken()
	if a == constants.EmptyString || a == b {
		t.Fatalf("session tokens not unique: %q %q", a, b)
	}

	raw, err := shared.GenerateRandomBytes(randomBytesLen)
	if err != nil || len(raw) != randomBytesLen {
		t.Fatalf("GenerateRandomBytes = %v (len %d)", err, len(raw))
	}
	enc := shared.Base64URLEncode(raw)
	dec, err := base64.RawURLEncoding.DecodeString(enc)
	if err != nil || !bytes.Equal(dec, raw) {
		t.Fatalf("base64url round-trip failed: %v", err)
	}
}

func TestIsError(t *testing.T) {
	target := constants.ErrMissingCredentialID
	if shared.IsError(nil, target) {
		t.Fatal("nil error matched a target")
	}
	if !shared.IsError(stringError(string(target)), target) {
		t.Fatal("matching error not detected")
	}
	if shared.IsError(stringError("other"), target) {
		t.Fatal("non-matching error matched")
	}
}

type stringError string

func (e stringError) Error() string { return string(e) }

// The JSON response helpers set the content type + status and encode a
// success/error envelope the dashboard expects.
func TestResponseHelpers(t *testing.T) {
	t.Run("success with data", func(t *testing.T) {
		w := httptest.NewRecorder()
		shared.SendSuccessResponse(w, "ok", map[string]any{"k": "v"})
		assertJSON(t, w, http.StatusOK, constants.JSONKeySuccess, true)
	})
	t.Run("success without data", func(t *testing.T) {
		w := httptest.NewRecorder()
		shared.SendSuccessResponse(w, "ok", nil)
		assertJSON(t, w, http.StatusOK, constants.JSONKeyMessage, "ok")
	})
	t.Run("error", func(t *testing.T) {
		w := httptest.NewRecorder()
		shared.SendErrorResponse(w, http.StatusBadRequest, stringError("bad"))
		assertJSON(t, w, http.StatusBadRequest, constants.JSONKeyError, true)
		assertJSON(t, w, http.StatusBadRequest, refusalCodeKey, nil)
	})
	t.Run("refusal keeps its message and adds its code", func(t *testing.T) {
		w := httptest.NewRecorder()
		shared.SendErrorResponse(w, http.StatusForbidden, shared.Refuse(refusalCode, stringError("refused")))
		assertJSON(t, w, http.StatusForbidden, constants.JSONKeyMessage, "refused")
		assertJSON(t, w, http.StatusForbidden, refusalCodeKey, refusalCode)
	})
	t.Run("handle error logs and responds", func(t *testing.T) {
		w := httptest.NewRecorder()
		shared.HandleError(w, stringError("boom"), http.StatusUnauthorized, "log this")
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
	})
}

func TestDecodeRequestBody(t *testing.T) {
	var out map[string]string
	ok := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testPath, bytes.NewBufferString(`{"a":"b"}`))
	if err := shared.DecodeRequestBody(ok, &out); err != nil || out["a"] != "b" {
		t.Fatalf("decode valid body = %v, out=%v", err, out)
	}
	bad := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testPath, bytes.NewBufferString(`{bad`))
	if shared.DecodeRequestBody(bad, &out) == nil {
		t.Fatal("malformed body decoded without error")
	}

	huge := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testPath,
		strings.NewReader(`{"a":"`+strings.Repeat("b", constants.MaxRequestBodyBytes)+`"}`))
	err := shared.DecodeRequestBody(huge, &out)
	if !errors.Is(err, requestutils.ErrRequestBodyTooLarge) {
		t.Fatalf("oversized body err = %v, want %v", err, requestutils.ErrRequestBodyTooLarge)
	}
	w := httptest.NewRecorder()
	shared.SendErrorResponse(w, http.StatusBadRequest, err)
	assertJSON(t, w, http.StatusRequestEntityTooLarge, constants.JSONKeyError, true)
}

// Auth errors map to 400 only for a missing credential id; everything else is a
// 401 so probing does not leak which step failed.
func TestGetStatusCodeForAuthError(t *testing.T) {
	if got := shared.GetStatusCodeForAuthError(stringError(string(constants.ErrMissingCredentialID))); got != http.StatusBadRequest {
		t.Fatalf("missing credential id = %d, want 400", got)
	}
	if got := shared.GetStatusCodeForAuthError(stringError("nope")); got != http.StatusUnauthorized {
		t.Fatalf("generic auth error = %d, want 401", got)
	}
}

func assertJSON(t *testing.T, w *httptest.ResponseRecorder, wantCode int, key string, wantVal any) {
	t.Helper()
	if w.Code != wantCode {
		t.Fatalf("status = %d, want %d", w.Code, wantCode)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("response not JSON: %v", err)
	}
	if body[key] != wantVal {
		t.Fatalf("body[%q] = %v, want %v", key, body[key], wantVal)
	}
}

// A refused session is a verdict with its own status, and the OIDC callback, which wraps the error before it answers,
// keeps that status and the refusal's code. Anything else is a fault.
func TestGetStatusCodeForSessionError(t *testing.T) {
	unproven := shared.Refuse(constants.RefusalBootstrapSessionUnproven, errors.New(string(constants.ErrBootstrapSessionUnproven)))
	cases := []struct {
		err  error
		want int
	}{
		{unproven, http.StatusForbidden},
		{errors.New(string(constants.ErrUserSuspended)), http.StatusForbidden},
		{errors.New(string(constants.ErrUserNotFound)), http.StatusNotFound},
		{errors.New(string(constants.ErrAccountRecovering)), http.StatusConflict},
		{errors.New(string(constants.ErrFailedCreateSession)), http.StatusInternalServerError},
	}
	for _, c := range cases {
		if got := shared.GetStatusCodeForSessionError(c.err); got != c.want {
			t.Errorf("status of %q = %d, want %d", c.err, got, c.want)
		}
	}

	w := httptest.NewRecorder()
	shared.SendErrorResponse(w, shared.GetStatusCodeForSessionError(unproven), fmt.Errorf(string(constants.ErrOIDCCreateSessionFailed), unproven))
	if w.Code != http.StatusForbidden {
		t.Fatalf("callback status = %d, want %d", w.Code, http.StatusForbidden)
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body[refusalCodeKey] != constants.RefusalBootstrapSessionUnproven {
		t.Fatalf("callback code = %v, want %s", body[refusalCodeKey], constants.RefusalBootstrapSessionUnproven)
	}
}
