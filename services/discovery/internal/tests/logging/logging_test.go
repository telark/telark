package logging

import (
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/telark/telark/services/discovery/internal/constants"
)

const serviceRoot = "../../.."

var forbidden = []struct {
	name string
	re   *regexp.Regexp
}{
	{"whole message object as format argument", regexp.MustCompile(`fmt\.(Sprintf|Errorf)\([^)]*\)[^)]*,\s*(m|msg|msgs|message)\s*,`)},
	{"verbose struct formatting verb", regexp.MustCompile(`%[+#]v`)},
}

func TestNoWholeMessageLogging(t *testing.T) {
	var findings []string

	root, err := os.OpenRoot(serviceRoot)
	if err != nil {
		t.Fatalf("open service root: %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })
	for _, pattern := range []string{"internal/applyupdates/*.go", "internal/webhooks/*.go"} {
		paths, err := fs.Glob(root.FS(), pattern)
		if err != nil || len(paths) == constants.DefaultInitValue {
			t.Fatalf("no source matches %s (%v)", pattern, err)
		}
		for _, path := range paths {
			content, err := fs.ReadFile(root.FS(), path)
			if err != nil {
				t.Fatal(err)
			}
			findings = append(findings, findingsIn(path, content)...)
		}
	}
	if len(findings) > constants.DefaultInitValue {
		t.Fatalf("log calls must never format a whole message or struct:\n%s", strings.Join(findings, "\n"))
	}
}

func findingsIn(path string, content []byte) []string {
	var findings []string
	for i, line := range strings.Split(string(content), "\n") {
		for _, f := range forbidden {
			if f.re.MatchString(line) {
				findings = append(findings, path+":"+strconv.Itoa(i+1)+": "+f.name+": "+strings.TrimSpace(line))
			}
		}
	}
	return findings
}
