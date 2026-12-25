package images

import (
	"cmp"
	"regexp"
	"strconv"

	"github.com/telark/telark/internal/kcore/constants"
)

const (
	groupMajor = iota + 1
	groupMinor
	groupPatch
	groupFlavor
)

// Masterminds/semver is not used: it reads the flavor as a pre-release and accepts a bare number such as a date tag.
var versionPattern = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})(?:\.(\d{1,9}))?(?:-([0-9A-Za-z.]+))?$`)

func VersionOf(tag string) (Version, bool) {
	m := versionPattern.FindStringSubmatch(tag)
	if m == nil {
		return Version{}, false
	}
	return Version{Major: number(m[groupMajor]), Minor: number(m[groupMinor]), Patch: number(m[groupPatch]), Flavor: m[groupFlavor]}, true
}

// Compare orders two versions of one flavor; callers check Flavor first.
func Compare(a, b Version) int {
	return cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch))
}

// At most 9 digits, so Atoi never fails on a match; an absent patch reads as 0
// without the error Atoi would build for it.
func number(s string) int {
	if s == constants.EmptyString {
		return constants.ZeroValue
	}
	n, _ := strconv.Atoi(s)
	return n
}
