package process_test

import (
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"

	"github.com/telark/telark/services/discovery/internal/constants"
	"github.com/telark/telark/services/discovery/internal/scanner/process"
)

const (
	root = 0
	// The shell's parent is the test process, so the command stays a literal (gosec G204).
	readParentEnviron = "cat /proc/$PPID/environ"
)

func TestAChildCannotReadTheEnvironment(t *testing.T) {
	if err := exec.CommandContext(t.Context(), "sh", "-c", readParentEnviron).Run(); err != nil {
		t.Fatalf("a child can't read it before either: %v", err)
	}
	if err := process.Hide(); err != nil {
		t.Fatal(err)
	}
	dumpable, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_GET_DUMPABLE,
		constants.DefaultInitValue, constants.DefaultInitValue)
	if errno != constants.DefaultInitValue || dumpable != constants.DefaultInitValue {
		t.Fatalf("dumpable = %d (%v)", dumpable, errno)
	}
	if os.Getuid() == root {
		t.Skip("root reads every process")
	}
	if err := exec.CommandContext(t.Context(), "sh", "-c", readParentEnviron).Run(); err == nil {
		t.Fatal("a child read the environment")
	}
	// What the scanner and its runtime read of their own.
	if _, err := os.ReadFile("/proc/self/cgroup"); err != nil {
		t.Fatal(err)
	}
	if runtime.GOMAXPROCS(constants.DefaultInitValue) <= constants.DefaultInitValue || os.Getenv("PATH") == "" {
		t.Fatal("the process lost its own view")
	}
}
