package protection

import (
	"net/http"

	"github.com/telark/telark/internal/api/messages"
	"github.com/telark/telark/internal/api/plans"
	"github.com/telark/telark/internal/api/response"
)

func GetTemplates(w http.ResponseWriter, _ *http.Request) {
	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		string(messages.SuccessListRes),
		TemplatesResponse{Templates: plans.Templates, EnforcementAvailable: EnforcementAvailable()},
		nil,
	)
}
