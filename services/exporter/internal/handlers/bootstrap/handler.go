package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/telark/telark/internal/data/resources/telarkconfig"
	eps "github.com/telark/telark/internal/rest/endpoints/bootstrap"
	"github.com/telark/telark/internal/rest/response"
	responseutils "github.com/telark/telark/internal/rest/utils/response"
	"github.com/telark/telark/services/exporter/internal/authrequests"
	"github.com/telark/telark/services/exporter/internal/authz"
	"github.com/telark/telark/services/exporter/internal/bootstrap"
	"github.com/telark/telark/services/exporter/internal/constants"
	passkeyexp "github.com/telark/telark/services/exporter/internal/exporters/auth/passkey"
	notiftypes "github.com/telark/telark/services/exporter/internal/types/notifications"
	authutils "github.com/telark/telark/services/exporter/internal/utils/auth/shared"
	"github.com/telark/telark/services/exporter/internal/utils/performance"
	sharedutils "github.com/telark/telark/services/exporter/internal/utils/shared"
)

var refusals = map[error]int{
	bootstrap.ErrEmail:            http.StatusBadRequest,
	bootstrap.ErrAuthRequestName:  http.StatusBadRequest,
	bootstrap.ErrReason:           http.StatusBadRequest,
	bootstrap.ErrNoRequest:        http.StatusNotFound,
	authrequests.ErrNotFound:      http.StatusNotFound,
	bootstrap.ErrAuthRequestOff:   http.StatusConflict,
	bootstrap.ErrNotPinned:        http.StatusConflict,
	bootstrap.ErrNotPending:       http.StatusConflict,
	bootstrap.ErrExpired:          http.StatusConflict,
	bootstrap.ErrNotEligible:      http.StatusConflict,
	bootstrap.ErrEnrolled:         http.StatusConflict,
	bootstrap.ErrReissue:          http.StatusConflict,
	bootstrap.ErrContended:        http.StatusConflict,
	bootstrap.ErrNoTarget:         http.StatusConflict,
	bootstrap.ErrRecoveryApproval: http.StatusConflict,
	bootstrap.ErrKeep:             http.StatusConflict,
	bootstrap.ErrFreezeRequest:    http.StatusBadRequest,
	bootstrap.ErrFreezeWindow:     http.StatusBadRequest,
	bootstrap.ErrFreezeLost:       http.StatusConflict,
	bootstrap.ErrNotReset:         http.StatusConflict,
	bootstrap.ErrCoSign:           http.StatusForbidden,
	bootstrap.ErrApprovalProof:    http.StatusForbidden,
	bootstrap.ErrNoAnchor:         http.StatusConflict,
	bootstrap.ErrAnchored:         http.StatusConflict,
	bootstrap.ErrAnchorFull:       http.StatusConflict,
	bootstrap.ErrDeviceBound:      http.StatusConflict,
}

func GetStatus() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status, notifyAdmins, err := bootstrap.View()
		if err != nil {
			responseutils.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, err.Error(), nil, err)
			return
		}
		// A replacement's target is or may become the bootstrap account.
		masked := authz.MasksIdentity(r, status.UserID, true)
		if masked {
			// The anchor and the freeze are the account's own and auth's, like its passkey list.
			status.Email, status.Passkeys, status.Freeze = constants.EmptyString, nil, nil
			for i := range status.Requests {
				status.Requests[i].TargetEmail = constants.EmptyString
			}
		}
		// With alerts off, the record is the bootstrap account's alone, like the notices.
		if masked && !notifyAdmins {
			status.Requests = nil
		}
		responseutils.SendResponse(w, http.StatusOK, response.OperationSuccess, string(constants.MsgBootstrapStatusRead),
			eps.StatusResult{BootstrapStatus: *status, NotifyAdmins: notifyAdmins, WaitHours: bootstrap.WaitHours()})
	}
}

func OpenRequest(optimizer *performance.Optimizer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := decode[eps.OpenBody](w, r)
		if !ok {
			return
		}
		outcome, err := bootstrap.Open(optimizer, body.Email, body.AuthRequest)
		respond(w, outcome, err)
	}
}

func ApproveRequest() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := sharedutils.GetPathParam(w, r, constants.IDParam)
		if err != nil {
			return
		}
		body, ok := decode[eps.ApproveBody](w, r)
		if !ok {
			return
		}
		outcome, err := bootstrap.Approve(id, body.Assertion)
		respond(w, outcome, err)
	}
}

func CancelRequest(optimizer *performance.Optimizer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := sharedutils.GetPathParam(w, r, constants.IDParam)
		if err != nil {
			return
		}
		body, ok := decode[eps.CancelBody](w, r)
		if !ok {
			return
		}
		outcome, err := bootstrap.Cancel(optimizer, id, body.Reason)
		respond(w, outcome, err)
	}
}

func CompleteRequest(optimizer *performance.Optimizer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := sharedutils.GetPathParam(w, r, constants.IDParam)
		if err != nil {
			return
		}
		body, ok := decode[eps.CompleteBody](w, r)
		if !ok {
			return
		}
		outcome, err := bootstrap.Complete(optimizer, id, body.Revoke, body.Keep)
		respond(w, outcome, err)
	}
}

func Freeze() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := decode[eps.FreezeBody](w, r)
		if !ok {
			return
		}
		result, err := bootstrap.Freeze(body.RequestID)
		respondFreeze(w, result, err)
	}
}

// With a link's digest the freeze becomes that link's, for its window; without one it is extended as it stands.
func ExtendFreeze() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := decode[eps.FreezeBody](w, r)
		if !ok {
			return
		}
		if body.LinkDigest == constants.EmptyString {
			result, err := bootstrap.Extend(body.Generation)
			respondFreeze(w, result, err)
			return
		}
		result, err := bootstrap.ForLink(body.Generation, body.LinkDigest, time.Duration(body.WindowSeconds)*time.Second)
		respondFreeze(w, result, err)
	}
}

func Thaw() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := decode[eps.FreezeBody](w, r)
		if !ok {
			return
		}
		result, err := bootstrap.Thaw(body.Generation)
		respondFreeze(w, result, err)
	}
}

// The policy let only a holder of authrequests/reset ask, and every active Admin on ALL hears of it whatever the switch
// says: the account's passkeys just went without its owner's word.
func ResetAccount(optimizer *performance.Optimizer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, ok := decode[eps.ResetBody](w, r)
		if !ok {
			return
		}
		wipe, err := bootstrap.Reset(optimizer, body.AuthRequest)
		if err != nil {
			refuse(w, err, nil)
			return
		}
		message := fmt.Sprintf(constants.NotifBootstrapResetMessage, wipe.RequestedBy)
		notify(wipe.Pinned, nil, constants.NotifBootstrapResetTitle, message, message, notiftypes.SeverityWarning, true)
		responseutils.SendResponse(w, http.StatusOK, response.OperationSuccess, string(constants.MsgBootstrapReset), nil)
	}
}

// The passkey is stored only once the anchor took it, inside the fence like every passkey write, and a store that
// fails takes its anchor entry back.
func AddPasskey(optimizer *performance.Optimizer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		spec, err := sharedutils.GetSpec(w, r)
		if err != nil {
			return
		}
		body, ok := typed[eps.AddPasskeyBody](w, spec)
		if !ok {
			return
		}
		passkey, isObject := spec[constants.FieldPasskey].(map[string]any)
		if !isObject {
			responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, string(constants.ErrBootstrapPasskeyRequired), nil)
			return
		}
		release, ok := authz.GuardFence(w, r, body.Passkey.UserID)
		if !ok {
			return
		}
		defer release()
		if err := bootstrap.AddPasskey(&body.Passkey, body.IssuedAt, body.Assertion); err != nil {
			refuse(w, err, nil)
			return
		}
		rc := sharedutils.NewResponseCapture(w)
		passkeyexp.CreatePasskeyByUser(r.Context(), rc, passkey, body.Passkey.UserID)
		authutils.InvalidateResourceCaches(optimizer, constants.ResourceUserPasskey, string(constants.OpCreate), constants.EmptyString)
		if rc.Status() != http.StatusOK {
			bootstrap.Unanchor(body.Passkey.UserID, body.Passkey.CredentialID)
		}
	}
}

func respondFreeze(w http.ResponseWriter, result *eps.FreezeResult, err error) {
	if err != nil {
		refuse(w, err, nil)
		return
	}
	responseutils.SendResponse(w, http.StatusOK, response.OperationSuccess, string(constants.MsgBootstrapFreezeUpdated), result)
}

func decode[T any](w http.ResponseWriter, r *http.Request) (*T, bool) {
	body, err := sharedutils.GetSpec(w, r)
	if err != nil {
		return nil, false
	}
	return typed[T](w, body)
}

func typed[T any](w http.ResponseWriter, body map[string]any) (*T, bool) {
	result, err := sharedutils.ExtractStructFromBody[T](body)
	if err != nil {
		responseutils.SendResponse(w, http.StatusBadRequest, response.OperationError, err.Error(), nil)
		return nil, false
	}
	return result, true
}

// A change whose revocation failed after the status was written still reports the change. A completion or a link may
// mean the account changed hands, so every active Admin on ALL hears of it whatever the switch says.
func respond(w http.ResponseWriter, outcome *bootstrap.Outcome, err error) {
	for _, request := range outcome.Changed {
		title, message, masked, severity := notice(request)
		notify(outcome.Pinned, about(request), title, message, masked, severity, request.State == telarkconfig.BootstrapStateCompleted)
	}
	if outcome.Issued {
		title, message := issued(outcome.Result.Request)
		notify(outcome.Pinned, about(outcome.Result.Request), title, message, message, notiftypes.SeverityWarning, true)
	}
	if err == nil {
		responseutils.SendResponse(w, http.StatusOK, response.OperationSuccess, string(constants.MsgBootstrapRequestUpdated), outcome.Result)
		return
	}
	refuse(w, err, outcome.Result)
}

// A refusal is an answer, sent with what it concerns. Anything else is a fault.
func refuse(w http.ResponseWriter, err error, data any) {
	for refusal, status := range refusals {
		if errors.Is(err, refusal) {
			responseutils.SendResponse(w, status, response.OperationError, err.Error(), data)
			return
		}
	}
	responseutils.LogAndSendResponse(w, http.StatusInternalServerError, response.OperationError, err.Error(), nil, err)
}
