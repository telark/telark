package shared

import (
	"cmp"
	"net/http"
	"os"
	"strings"

	dataconstants "github.com/telark/telark/internal/data/constants"
	"github.com/telark/telark/internal/rest/constants"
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
	return cmp.Or(os.Getenv(dataconstants.EnvServiceTokenFile), dataconstants.DefaultServiceTokenFile)
}

// The receiver authorizes the caller by this token, not by network position;
// without one the request goes out unidentified and is refused there, on purpose.
func applyServiceToken(req *http.Request) {
	token := ServiceToken()
	if token == constants.EmptyString {
		return
	}
	req.Header.Set(dataconstants.HeaderServiceToken, token)
}
