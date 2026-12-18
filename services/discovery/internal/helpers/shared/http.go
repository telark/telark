package shared

import (
	"encoding/json"
	"net/http"

	requestutils "github.com/telark/telark/internal/rest/utils/request"
	"github.com/telark/telark/services/discovery/internal/constants"
)

func GetPathParam(w http.ResponseWriter, r *http.Request, param string) (string, error) {
	return requestutils.PathParam(w, r, param)
}

// Bounded and strict: an oversized body or a field the handler does not know is refused.
func DecodeJSONStrict(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, constants.MaxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	return decoder.Decode(target)
}
