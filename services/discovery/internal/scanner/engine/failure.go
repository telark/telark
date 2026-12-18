package engine

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	imagedata "github.com/telark/telark/internal/data/images"
	"github.com/telark/telark/services/discovery/internal/scanner/constants"
)

var (
	errAuthentication = errors.New(string(constants.ErrAuthentication))
	errRateLimited    = errors.New(string(constants.ErrRateLimited))
	errMissing        = errors.New(string(constants.ErrMissing))
	errUnreachable    = errors.New(string(constants.ErrUnreachable))
	errTooLarge       = errors.New(string(constants.ErrTooLarge))
	errTimeout        = errors.New(string(constants.ErrTimeout))
	errPlatform       = errors.New(string(constants.ErrPlatform))
	errNoDatabase     = errors.New(string(constants.ErrNoDatabase))
	errNoJavaDatabase = errors.New(string(constants.ErrNoJavaDatabase))
)

// Trivy exits 1 for every failure, so its text tells them apart, the most specific first. Recorded from the pinned version.
var patterns = []pattern{
	{"first run cannot skip downloading java db", errNoJavaDatabase},
	{"first run cannot skip downloading db", errNoDatabase},
	{"exceeds maximum allowed size", errTooLarge},
	{"higher timeout value", errTimeout},
	{"context deadline exceeded", errTimeout},
	{"toomanyrequests", errRateLimited},
	{"status code 429", errRateLimited},
	{": unauthorized:", errAuthentication},
	{": denied:", errAuthentication},
	{"status code 401", errAuthentication},
	{"status code 403", errAuthentication},
	{"manifest_unknown", errMissing},
	{"name_unknown", errMissing},
	{"status code 404", errMissing},
	{"no child with platform", errPlatform},
	{"remote error: get", errUnreachable},
	{"dial tcp", errUnreachable},
}

func classify(stderr string) error {
	text := strings.ToLower(stderr)
	for _, p := range patterns {
		if strings.Contains(text, p.text) {
			return p.err
		}
	}
	// The registry wrote part of it, and it goes into the log.
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return space
	}, stderr))
	return fmt.Errorf(string(constants.ErrEngine), text[max(len(text)-logTail, none):])
}

// NeedsToken holds when a pull token could turn the failure into a pull.
func NeedsToken(err error) bool {
	return errors.Is(err, errAuthentication) || errors.Is(err, errRateLimited)
}

// TooLarge is the failure of an image whose scan took the whole container down with it.
func TooLarge(attempts int) error {
	return fmt.Errorf(string(constants.ErrAttempts), errTooLarge, attempts)
}

// ReasonOf names a failure the way summaries do, never in the registry's or Trivy's words.
func ReasonOf(err error) string {
	switch {
	case errors.Is(err, errAuthentication):
		return imagedata.RegistryAuth
	case errors.Is(err, errMissing):
		return imagedata.RegistryMissing
	case errors.Is(err, errTooLarge):
		return imagedata.RegistryTooLarge
	case errors.Is(err, errRateLimited), errors.Is(err, errUnreachable):
		return imagedata.RegistryUnreachable
	case errors.Is(err, errTimeout):
		return imagedata.ScanTimeout
	case errors.Is(err, errPlatform):
		return imagedata.ScanPlatform
	case errors.Is(err, errNoDatabase), errors.Is(err, errNoJavaDatabase):
		return imagedata.ScanNoDatabase
	default:
		return imagedata.ScanError
	}
}

// Write keeps the end of the stream, where Trivy prints what stopped it.
func (t *tail) Write(p []byte) (int, error) {
	t.data = append(t.data, p...)
	if over := len(t.data) - stderrTail; over > none {
		t.data = append(t.data[:none], t.data[over:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	return string(t.data)
}
