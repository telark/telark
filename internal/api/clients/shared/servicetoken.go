package shared

import (
	"cmp"
	"net/http"
	"os"
	"strings"

	"github.com/telark/telark/internal/api/constants"
)

// Read on every call: the kubelet replaces the file before the token expires.
func ServiceToken() string {
	raw, err := os.ReadFile(serviceTokenFile())
	if err != nil {
		return constants.EmptyString
	}
	return strings.TrimSpace(string(raw))
}

func serviceTokenFile() string {
	return cmp.Or(os.Getenv(constants.EnvServiceTokenFile), constants.DefaultServiceTokenFile)
}

// The receiver authorizes the caller by this token, not by network position;
// without one the request goes out unidentified and is refused there, on purpose.
func applyServiceToken(req *http.Request) {
	token := ServiceToken()
	if token == constants.EmptyString {
		return
	}
	req.Header.Set(constants.HeaderServiceToken, token)
}
