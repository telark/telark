package telarkconfig

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/telark/telark/internal/data/resources/telarkconfig"
)

const (
	linkDigest   = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	otherDigest  = "60303ae22b998861bce3b28f33eec1be758a213c86c93c076dbe9f558c11c752"
	garbledEnd   = "not a time"
	frozenAt     = "2026-10-16T00:00:00Z"
	generation   = 3
	anchoredJSON = `{"generation":3,"passkeys":[{"credentialId":"cred","publicKey":"key","addedAt":"2026-10-16T00:00:00Z",` +
		`"addedBy":"seed","backupEligible":false}],"freeze":{"linkDigest":"","startedAt":"2026-10-16T00:00:00Z","expiresAt":"2026-10-16T00:02:00Z"}}`
)

// A freeze holds until its end, an end that doesn't parse holds for good, and only the link the freeze names passes it.
func TestBootstrapFreeze(t *testing.T) {
	at, err := time.Parse(time.RFC3339, frozenAt)
	if err != nil {
		t.Fatal(err)
	}
	frozen := func(expiresAt, digest string) *telarkconfig.BootstrapStatus {
		return &telarkconfig.BootstrapStatus{Freeze: &telarkconfig.BootstrapFreeze{ExpiresAt: expiresAt, LinkDigest: digest}}
	}
	later, earlier := at.Add(time.Minute).Format(time.RFC3339), at.Add(-time.Minute).Format(time.RFC3339)
	var none *telarkconfig.BootstrapStatus
	cases := []struct {
		name         string
		status       *telarkconfig.BootstrapStatus
		frozen, link bool
	}{
		{"no status", none, false, false},
		{"never frozen", &telarkconfig.BootstrapStatus{}, false, false},
		{"in force", frozen(later, ""), true, false},
		{"in force for the link", frozen(later, linkDigest), true, true},
		{"in force for another link", frozen(later, otherDigest), true, false},
		{"ended at this instant", frozen(at.Format(time.RFC3339), linkDigest), false, false},
		{"ended", frozen(earlier, linkDigest), false, false},
		{"an end that doesn't parse", frozen(garbledEnd, ""), true, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.status.Frozen(at); got != c.frozen {
				t.Errorf("frozen = %v, want %v", got, c.frozen)
			}
			if got := c.status.FrozenFor(at, linkDigest); got != c.link {
				t.Errorf("frozen for the link = %v, want %v", got, c.link)
			}
			if c.status.FrozenFor(at, "") {
				t.Error("a write without a link passes the freeze")
			}
		})
	}
}

// The anchor, the generation and the freeze are stored as written, and the generation stamps a write in decimal.
func TestAnchorRoundTrips(t *testing.T) {
	status := telarkconfig.BootstrapStatus{
		Generation: generation,
		Passkeys: []telarkconfig.BootstrapPasskey{{CredentialID: "cred", PublicKey: "key", AddedAt: "2026-10-16T00:00:00Z",
			AddedBy: telarkconfig.BootstrapAddedBySeed}},
		Freeze: &telarkconfig.BootstrapFreeze{StartedAt: "2026-10-16T00:00:00Z", ExpiresAt: "2026-10-16T00:02:00Z"},
	}
	raw, err := json.Marshal(status)
	if err != nil || string(raw) != anchoredJSON {
		t.Fatalf("stored %s (%v), want %s", raw, err, anchoredJSON)
	}
	if got := status.Stamp(); got != "3" {
		t.Fatalf("stamp = %q, want 3", got)
	}
	if got := (&telarkconfig.BootstrapStatus{}).Stamp(); got != "0" {
		t.Fatalf("stamp of an account never frozen = %q, want 0", got)
	}
}
