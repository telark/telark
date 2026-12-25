package applications

import (
	"net/http"

	"github.com/telark/telark/internal/api/response"
	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/coordination"
	redishelper "github.com/telark/telark/services/discovery/internal/helpers/redis"
)

func DiscoveryStatus(w http.ResponseWriter, r *http.Request) {
	status := coordination.CycleStatus(r.Context(), redishelper.NewRedisClient())
	response.LogAndSendResponse(
		w,
		http.StatusOK,
		response.OperationSuccess,
		string(constants.MsgDiscoveryStatusFetched),
		status,
		nil,
	)
}
