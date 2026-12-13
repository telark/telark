package authz

import (
	"errors"
	"net/http"

	authdata "github.com/telark/telark/internal/data/auth"
	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	pin "github.com/telark/telark/services/exporter/internal/bootstrap"
)

// The stamp is auth's (x-ware keeps it for a peer service only), and the caller releases an admitted write once it
// ended. A refused stamp is an answer; a fence that can't be read is a fault, and admits nothing either.
func GuardFence(w http.ResponseWriter, r *http.Request, userID string) (release func(), ok bool) {
	return fenced(w, r, userID, pin.Admit)
}

// For a passkey create that carries no co-sign, which the pinned account's anchor also refuses.
func GuardUnsignedPasskey(w http.ResponseWriter, r *http.Request, userID string, backupEligible bool) (release func(), ok bool) {
	return fenced(w, r, userID, func(userID string, stamped authdata.Stamp) (func(), error) {
		return pin.AdmitUnsigned(userID, stamped, backupEligible)
	})
}

func fenced(
	w http.ResponseWriter, r *http.Request, userID string, admit func(string, authdata.Stamp) (func(), error),
) (release func(), ok bool) {
	release, err := admit(userID, authdata.Stamp{
		Generation: r.Header.Get(dataconstants.HeaderAuthGeneration),
		Link:       r.Header.Get(dataconstants.HeaderAuthLink),
	})
	switch {
	case err == nil:
		return release, true
	case errors.Is(err, pin.ErrFrozen), errors.Is(err, pin.ErrStale), errors.Is(err, pin.ErrUnsigned),
		errors.Is(err, pin.ErrDeviceBound):
		responseutils.SendResponse(w, http.StatusConflict, response.OperationError, err.Error(), nil)
	default:
		responseutils.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, err.Error(), nil, err)
	}
	return nil, false
}
