package images

import (
	"regexp"
	"strings"

	"github.com/telark/telark/internal/kcore/constants"
)

const (
	pullablePrefix = "docker-pullable://"
	dockerPrefix   = "docker://"
)

var digestPattern = regexp.MustCompile(`^(?:sha256:[a-f0-9]{64}|sha512:[a-f0-9]{128})$`)

// ParseImageID reads a container status's imageID. Anything but a sha256 or sha512 digest is unresolved and never stored.
func ParseImageID(id string) (ImageID, bool) {
	if len(id) > MaxReferenceBytes {
		return ImageID{}, false
	}
	rest, docker := strings.CutPrefix(strings.TrimPrefix(id, pullablePrefix), dockerPrefix)
	digest := rest
	if i := strings.LastIndex(rest, digestSeparator); i >= constants.ZeroValue && !docker {
		digest = rest[i+len(digestSeparator):]
	}
	if !digestPattern.MatchString(digest) {
		return ImageID{}, false
	}
	return ImageID{Digest: digest, Local: digest == rest}, true
}
