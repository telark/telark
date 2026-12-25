package protection

import (
	"context"
	"errors"
	"net/http"

	planseps "github.com/telark/telark/internal/api/endpoints/plans"
	dataerrors "github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func Prepare(w http.ResponseWriter, r *http.Request) {
	svc, ok := readyService(w)
	if !ok {
		return
	}
	userID, ok := requireUser(w, r)
	if !ok {
		return
	}

	var req planseps.PrepareProtectionPlanRequest
	if !decodeBody(w, r, &req) {
		return
	}

	ctx, cancel := context.WithTimeout(detached(r), constants.ProtectionPlanDeployTimeout)
	defer cancel()

	plan, err := svc.Prepare(ctx, userID, &req)
	if err != nil {
		respondDomainError(w, err)
		return
	}

	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		planMessage(messages.SuccessCreateRes, plan.ID),
		plan,
		nil,
	)
}

func respondError(w http.ResponseWriter, status int, errCode dataerrors.Error, err error) {
	// A refusal is the caller's answer, not a failure: only a 5xx is logged.
	if status < http.StatusInternalServerError {
		response.SendResponse(w, status, response.OperationError, string(errCode), nil)
		return
	}
	if err == nil {
		err = errors.New(string(errCode))
	}
	response.LogAndSendResponse(w, status, response.OperationError, string(errCode), nil, err)
}
