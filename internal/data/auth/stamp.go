package auth

import "github.com/telark/telark/internal/data/constants"

// Unstamped for every account but the pinned bootstrap one, whose writes the exporter fences.
func (s Stamp) Headers() map[string]string {
	headers := map[string]string{}
	if s.Generation != constants.EmptyString {
		headers[constants.HeaderAuthGeneration] = s.Generation
	}
	if s.Link != constants.EmptyString {
		headers[constants.HeaderAuthLink] = s.Link
	}
	return headers
}
