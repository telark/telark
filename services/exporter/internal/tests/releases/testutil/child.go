package testutil

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

const (
	envChild  = "TELARK_TEST_CHILD"
	coverFlag = "-test.gocoverdir="
	timeFlag  = "-test.timeout="
)

// InChild runs a test that limits its whole process in one of its own: it is false in the parent, which has nothing left to do.
// The child gets no test log, a file the go command makes the parent write, but adds its coverage to the parent's.
func InChild(t *testing.T) bool {
	t.Helper()
	if os.Getenv(envChild) != "" {
		return true
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	shared := slices.DeleteFunc(slices.Clone(os.Args), func(arg string) bool {
		return !strings.HasPrefix(arg, coverFlag) && !strings.HasPrefix(arg, timeFlag)
	})
	child := &exec.Cmd{
		Path: self,
		Args: append([]string{self, "-test.v", "-test.run=^" + t.Name() + "$"}, shared...),
		Env:  append(os.Environ(), envChild+"=true"),
	}
	if out, err := child.CombinedOutput(); err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
		t.Errorf("in its own process: %v\n%s", err, out)
	}
	return false
}
