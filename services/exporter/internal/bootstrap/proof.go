package bootstrap

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/protocol/webauthncose"
	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	envmanager "github.com/telark/telark/services/exporter/internal/managers/envs"
)

var (
	ErrCoSign        = errors.New(string(constants.ErrBootstrapCoSign))
	ErrApprovalProof = errors.New(string(constants.ErrBootstrapApprovalProof))
	ErrSessionProof  = errors.New(string(constants.ErrBootstrapSessionProof))
	ErrDeviceBound   = errors.New(string(constants.ErrBootstrapDeviceBound))
)

// What the exporter can check of an assertion, and who signed it: a passkey of the anchor, over a challenge that ends in
// binding, as a webauthn.get with the user present, and verified when the act asks for it. The relying party follows
// the Host, so not its hash.
func proven(anchor []telarkconfig.BootstrapPasskey, assertion []byte, binding [sha256.Size]byte, verified bool) (string, bool) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(assertion)
	if err != nil {
		return constants.EmptyString, false
	}
	signer := slices.IndexFunc(anchor, func(key telarkconfig.BootstrapPasskey) bool { return key.CredentialID == parsed.ID })
	flags := parsed.Response.AuthenticatorData.Flags
	if signer < constants.DefaultInitValue || parsed.Response.CollectedClientData.Type != protocol.AssertCeremony ||
		!authdata.Bound(parsed.Response.CollectedClientData.Challenge, binding) ||
		!flags.HasUserPresent() || verified && !flags.HasUserVerified() || synced(anchor[signer].BackupEligible) ||
		synced(flags.HasBackupEligible()) || !signedBy(anchor[signer].PublicKey, parsed) {
		return constants.EmptyString, false
	}
	return parsed.ID, true
}

// With deviceBoundOnly, a passkey that can be synced or backed up is no key of the bootstrap account: by the anchor's
// record of it, or by the authenticator's own flag in what it signed.
func synced(backupEligible bool) bool {
	return backupEligible && envmanager.DeviceBoundOnly()
}

// Whether a time auth named is within BootstrapCoSignWindow of the exporter's clock, so a proof kept from then opens
// nothing later.
func recent(named string, at time.Time) bool {
	issued, err := time.Parse(time.RFC3339, named)
	return err == nil && at.Sub(issued).Abs() <= constants.BootstrapCoSignWindow
}

// A session is the pinned account's only while a passkey of the anchor signed in for its name and its times: one
// written on auth's word, or straight to the API server, resolves to nobody. Any other account's needs no proof, and
// only that answer is taken from the mirror: a proofless session of an account it doesn't pin. Every other one is
// decided on the API server's status, so a passkey taken out of the anchor ends its sessions at their next request.
func ProveSession(name string, session *authdata.Session) error {
	if session.Proof == constants.EmptyString && unpinnedOnMirror(session.UserID) {
		return nil
	}
	status, err := Status()
	if err != nil {
		return err
	}
	return sessionProof(status, name, session, time.Now().UTC())
}

// A proof opens its session only while the sign-in it names is recent, so a kept one can't bring back a session that
// ended. The write that follows is decided on the API server's status, never on the mirror.
func OpenSession(name string, session *authdata.Session) error {
	status, err := Status()
	if err != nil {
		return err
	}
	at := time.Now().UTC()
	if status.Pinned() && status.UserID == session.UserID && !recent(session.CreatedTimestamp, at) {
		return ErrSessionProof
	}
	return sessionProof(status, name, session, at)
}

func sessionProof(status *telarkconfig.BootstrapStatus, name string, session *authdata.Session, at time.Time) error {
	if !status.Pinned() || status.UserID != session.UserID {
		return nil
	}
	if !bounded(session, at) {
		return ErrSessionProof
	}
	binding := authdata.BindingOf(name, eps.ActionSignIn, session.CreatedTimestamp, session.ExpiresTimestamp)
	if _, ok := proven(status.Passkeys, []byte(session.Proof), binding, false); !ok {
		return ErrSessionProof
	}
	return nil
}

// A pinned session's times are held to what auth makes, whoever signed for them: a start that isn't ahead of the
// exporter's clock by more than BootstrapCoSignWindow, and an end after it by at most the configured session expiry.
func bounded(session *authdata.Session, at time.Time) bool {
	created, err := time.Parse(time.RFC3339, session.CreatedTimestamp)
	if err != nil {
		return false
	}
	expires, err := time.Parse(time.RFC3339, session.ExpiresTimestamp)
	return err == nil && !created.After(at.Add(constants.BootstrapCoSignWindow)) && expires.After(created) &&
		expires.Sub(created) <= envmanager.GetSessionExpiry()
}

func signedBy(publicKey string, parsed *protocol.ParsedCredentialAssertionData) bool {
	key, err := coseKey(publicKey)
	if err != nil {
		return false
	}
	clientData := sha256.Sum256(parsed.Raw.AssertionResponse.ClientDataJSON)
	signed := slices.Concat(parsed.Raw.AssertionResponse.AuthenticatorData, clientData[:])
	valid, err := webauthncose.VerifySignature(key, signed, parsed.Response.Signature)
	return err == nil && valid
}

// A passkey's stored public key, as auth saved it: base64 of the COSE key.
func coseKey(publicKey string) (any, error) {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err == nil {
		raw, err = authdata.COSEKeyOnly(raw)
	}
	if err != nil {
		return nil, err
	}
	return webauthncose.ParsePublicKey(raw)
}
