package bootstrap

import (
	"errors"
	"fmt"
	"slices"
	"time"

	authdata "github.com/telark/telark/internal/data/auth"
	"github.com/telark/telark/internal/data/resources/telarkconfig"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	passkeyutils "github.com/telark/telark/services/exporter/internal/utils/auth/passkey"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

var (
	ErrNoAnchor   = errors.New(string(constants.ErrBootstrapNoAnchor))
	ErrAnchored   = errors.New(string(constants.ErrBootstrapAnchored))
	ErrAnchorFull = errors.New(string(constants.ErrBootstrapAnchorFull))
)

// An empty anchor takes the pinned account's passkeys: at its first passkey, and at the first start of a release that
// has the anchor (trust on first upgrade).
func SeedAnchor() error {
	status, err := Status()
	if err != nil || !seedable(status) {
		return err
	}
	pinned := status.UserID
	keys, err := anchorOf(pinned, telarkconfig.BootstrapAddedBySeed, constants.EmptyString)
	if err != nil || len(keys) == constants.DefaultInitValue {
		return err
	}
	wrote := false
	_, err = update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		if wrote = status.UserID == pinned && seedable(status); wrote {
			status.Passkeys = keys
		}
		return wrote, nil
	})
	if err == nil && wrote {
		lg.Info(fmt.Sprintf(string(constants.InfBootstrapAnchored), len(keys), pinned))
	}
	return err
}

func seedable(status *telarkconfig.BootstrapStatus) bool {
	return status.Pinned() && len(status.Passkeys) == constants.DefaultInitValue
}

// The account's stored passkeys as anchor entries, or only the one with credential when it is set: at most
// BootstrapAnchorKept, the CRD's cap, and with deviceBoundOnly none that can be synced.
func anchorOf(userID, addedBy, credential string) ([]telarkconfig.BootstrapPasskey, error) {
	passkeys, err := passkeyutils.FindPasskeysByUserID(userID)
	if err != nil {
		return nil, err
	}
	at := stamp(time.Now().UTC())
	keys := make([]telarkconfig.BootstrapPasskey, constants.DefaultInitValue, len(passkeys))
	for _, passkey := range passkeys {
		id, backupEligible := credentialOf(passkey), specBool(passkey, constants.FieldBackupEligible)
		if id == constants.EmptyString || (credential != constants.EmptyString && id != credential) || synced(backupEligible) {
			continue
		}
		keys = append(keys, telarkconfig.BootstrapPasskey{
			CredentialID: id, PublicKey: specString(passkey, constants.FieldPublicKey), AddedAt: at, AddedBy: addedBy,
			BackupEligible: backupEligible,
		})
	}
	return keys[:min(len(keys), constants.BootstrapAnchorKept)], nil
}

// A passkey joins an anchor that holds some only on the word of one already in it, given within BootstrapCoSignWindow.
// The proof is checked on the status the write replaces, so its signer is anchored when the new entry lands.
func AddPasskey(passkey *authdata.Passkey, issuedAt string, assertion []byte) error {
	at := time.Now().UTC()
	if _, err := coseKey(passkey.PublicKey); err != nil || !recent(issuedAt, at) {
		return ErrCoSign
	}
	binding := authdata.BindingOf(passkey.CredentialID, eps.ActionAddPasskey, passkey.PublicKey, issuedAt)
	signer, proved := constants.EmptyString, false
	_, err := update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		if err := addable(status, passkey); err != nil {
			return false, err
		}
		if signer, proved = proven(status.Passkeys, assertion, binding, true); !proved {
			return false, ErrCoSign
		}
		status.Passkeys = append(status.Passkeys, telarkconfig.BootstrapPasskey{
			CredentialID: passkey.CredentialID, PublicKey: passkey.PublicKey, AddedAt: stamp(at),
			AddedBy: telarkconfig.BootstrapAddedByCoSign, BackupEligible: passkey.BackupEligible,
		})
		return true, nil
	})
	if err == nil {
		lg.Info(fmt.Sprintf(string(constants.InfBootstrapCoSigned), passkey.CredentialID, passkey.UserID, signer))
	}
	return err
}

func addable(status *telarkconfig.BootstrapStatus, passkey *authdata.Passkey) error {
	switch {
	case !status.Pinned() || status.UserID != passkey.UserID || len(status.Passkeys) == constants.DefaultInitValue:
		return ErrNoAnchor
	case synced(passkey.BackupEligible):
		return ErrDeviceBound
	case anchors(status, passkey.CredentialID):
		return ErrAnchored
	case len(status.Passkeys) >= constants.BootstrapAnchorKept:
		return ErrAnchorFull
	}
	return nil
}

func anchors(status *telarkconfig.BootstrapStatus, credential string) bool {
	return slices.ContainsFunc(status.Passkeys, func(key telarkconfig.BootstrapPasskey) bool { return key.CredentialID == credential })
}

// The anchor entry goes with its passkey, and what it proved with it, but never the last: an empty anchor would seed
// from the next passkey stored on auth's word. The passkey is gone by now, so a failure is only logged.
func Unanchor(userID, credential string) {
	removed := false
	_, err := update(func(status *telarkconfig.BootstrapStatus) (bool, error) {
		removed = status.Pinned() && status.UserID == userID && anchors(status, credential) &&
			len(status.Passkeys) > constants.DefaultIncrementValue
		if removed {
			status.Passkeys = slices.DeleteFunc(status.Passkeys, func(key telarkconfig.BootstrapPasskey) bool {
				return key.CredentialID == credential
			})
		}
		return removed, nil
	})
	if err != nil {
		lg.Error(fmt.Sprintf(string(constants.ErrBootstrapUnanchor), credential, userID, err))
		return
	}
	if removed {
		lg.Info(fmt.Sprintf(string(constants.InfBootstrapUnanchored), credential, userID))
	}
}

func specString(item unstructured.Unstructured, field string) string {
	value, _, _ := unstructured.NestedString(item.Object, constants.SpecField, field)
	return value
}

func specBool(item unstructured.Unstructured, field string) bool {
	value, _, _ := unstructured.NestedBool(item.Object, constants.SpecField, field)
	return value
}
