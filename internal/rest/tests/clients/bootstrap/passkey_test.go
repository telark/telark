package bootstrap

import (
	"encoding/json"
	"net/http"
	"testing"

	authdata "github.com/telark/telark/internal/data/auth"
	bootstrapeps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
)

const (
	addPath   = "/api/v1/bootstrap/passkeys"
	issuedAt  = "2026-01-01T00:00:00Z"
	assertion = `{"id":"signer","action":"add-passkey"}`
)

// The exporter derives the binding from what it is sent, so the passkey, the issue time and the assertion reach it as
// auth holds them.
func TestAddPasskeySendsThePasskeyWithItsCoSign(t *testing.T) {
	client, got := serve(t, okBody)
	sent := bootstrapeps.AddPasskeyBody{
		Passkey:  authdata.Passkey{UserID: "u-1", CredentialID: "cred", PublicKey: "key", DeviceName: "laptop", DeviceType: "platform"},
		IssuedAt: issuedAt, Assertion: json.RawMessage(assertion),
	}
	if resp := client.AddPasskey(sent, authdata.Stamp{}); resp == nil || resp.Status != http.StatusOK {
		t.Fatalf("expected status %d, got %+v", http.StatusOK, resp)
	}
	if got.method != http.MethodPost || got.path != addPath || got.token != testServiceToken {
		t.Fatalf("expected POST %s as the service, got %s %s token=%q", addPath, got.method, got.path, got.token)
	}
	var received bootstrapeps.AddPasskeyBody
	if err := json.Unmarshal([]byte(got.body), &received); err != nil {
		t.Fatal(err)
	}
	if received.Passkey != sent.Passkey || received.IssuedAt != issuedAt || string(received.Assertion) != assertion {
		t.Fatalf("body = %s, want the passkey, %s and %s", got.body, issuedAt, assertion)
	}
}
