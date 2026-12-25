package config

import (
	"fmt"
	"net/http"

	"github.com/telark/telark/internal/api/errors"
	"github.com/telark/telark/internal/api/logger"
	"github.com/telark/telark/internal/api/messages"
	telarkconfigresource "github.com/telark/telark/internal/api/resources/telarkconfig"
	"github.com/telark/telark/services/auth/internal/authz"
	"github.com/telark/telark/services/auth/internal/clients"
	authconfig "github.com/telark/telark/services/auth/internal/config"
	"github.com/telark/telark/services/auth/internal/constants"
	oidchelper "github.com/telark/telark/services/auth/internal/helpers/oidc"
	"github.com/telark/telark/services/auth/internal/helpers/shared"
)

var lg = logger.GetLogger(constants.LoggerPrefixHandler)

// Unauthenticated, so it carries only what the login form needs, read from the
// cached config: page loads never reach the exporter more than once per TTL.
func GetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := authconfig.TelarkConfig()
	capabilities := authconfig.GetCapabilities()
	data := map[string]any{
		// Both stay stored for a switch back to RBAC, but their routes are off without it.
		constants.JSONKeySelfRegEnabled: capabilities.RBAC && cfg.SelfRegistration.Enabled,
		constants.JSONKeyOIDCEnabled:    false,
		constants.JSONKeyCapabilities:   capabilities,
	}

	oidc := cfg.OIDC
	oidc.GoogleJWKJSON = oidchelper.TrustJWK()
	if capabilities.RBAC && oidchelper.Usable(oidc) {
		data[constants.JSONKeyOIDCEnabled] = true
		data[constants.JSONKeyGoogleClientID] = oidc.GoogleClientID
	}

	shared.SendSuccessResponse(w, constants.ConfigMessage, data)
}

func SetSelfRegistration(w http.ResponseWriter, r *http.Request) {
	setBootstrapSetting[telarkconfigresource.SelfRegistrationConfig](w, r, telarkconfigresource.FieldSelfRegistration,
		constants.ErrSelfRegistrationSaveFailed, constants.SuccessSelfRegistrationUpdated)
}

func SetAuthAlerts(w http.ResponseWriter, r *http.Request) {
	setBootstrapSetting[telarkconfigresource.AuthAlertsConfig](w, r, telarkconfigresource.FieldAuthAlerts,
		constants.ErrAuthAlertsSaveFailed, constants.SuccessAuthAlertsUpdated)
}

// The exporter takes these settings from auth only, so the bootstrap check here is the whole gate.
func setBootstrapSetting[T any](w http.ResponseWriter, r *http.Request, field string, failed errors.Error, saved messages.Message) {
	if status, err := authz.GuardBootstrapCaller(r.Context()); err != nil {
		shared.SendErrorResponse(w, status, err)
		return
	}

	var req T
	if err := shared.DecodeRequestBody(r, &req); err != nil {
		shared.SendErrorResponse(w, http.StatusBadRequest, err)
		return
	}

	resp := clients.GetConfigClient().PatchConfig(map[string]any{field: req})
	if resp.Status != http.StatusOK {
		err := fmt.Errorf(string(failed), resp.Status)
		shared.HandleError(w, err, http.StatusInternalServerError, err.Error())
		return
	}

	lg.Info(string(saved))
	shared.SendSuccessResponse(w, string(saved), req)
}
