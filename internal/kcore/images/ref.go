package images

import (
	"regexp"
	"strings"

	"github.com/telark/telark/internal/kcore/constants"
)

const (
	MaxReferenceBytes = 512

	defaultRegistry   = "docker.io"
	defaultRepoPrefix = "library/"
	localhost         = "localhost"
	pathSeparator     = "/"
	tagSeparator      = ":"
	digestSeparator   = "@"
	hostMarkers       = ".:"
)

// The analyzer's IMAGE_REFERENCE_PATTERN (core/constants.py): Go's regexp is linear, so the input bound only caps the work.
var referencePattern = regexp.MustCompile(`^(?:[a-zA-Z0-9](?:[a-zA-Z0-9.-]*[a-zA-Z0-9])?(?::\d+)?/)?` +
	`[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*` +
	`(?::[\w][\w.-]{0,127})?(?:@[a-z0-9]+:[a-fA-F0-9]{32,})?$`)

// ParseReference follows the analyzer's image_parts, so both name a repository the same way.
func ParseReference(spec string) (Reference, bool) {
	if len(spec) > MaxReferenceBytes || !referencePattern.MatchString(spec) {
		return Reference{}, false
	}
	name, digest, _ := strings.Cut(spec, digestSeparator)
	registry, path := defaultRegistry, name
	if first, rest, found := strings.Cut(name, pathSeparator); found && isRegistryHost(first) {
		registry, path = first, rest
	}
	repository, tag := path, constants.EmptyString
	if i := strings.LastIndex(path, tagSeparator); i > strings.LastIndex(path, pathSeparator) {
		repository, tag = path[:i], path[i+len(tagSeparator):]
	}
	if registry == defaultRegistry && !strings.Contains(repository, pathSeparator) {
		repository = defaultRepoPrefix + repository
	}
	return Reference{Repository: registry + pathSeparator + repository, Tag: tag, Digest: digest}, true
}

func isRegistryHost(first string) bool {
	return strings.ContainsAny(first, hostMarkers) || first == localhost
}
