package request

import (
	"strings"

	"github.com/telark/telark/internal/rest/constants"
)

func MatchesIfNoneMatch(header, etag string) bool {
	// RFC 9110 compares If-None-Match weakly: a proxy that compresses the body (nginx)
	// turns a strong "x" into W/"x", and the client sends that back.
	opaque := strings.TrimPrefix(etag, constants.WeakETagPrefix)
	for candidate := range strings.SplitSeq(header, constants.ETagListSeparator) {
		tag := strings.TrimSpace(candidate)
		if tag == constants.ETagWildcard || strings.TrimPrefix(tag, constants.WeakETagPrefix) == opaque {
			return true
		}
	}
	return false
}
