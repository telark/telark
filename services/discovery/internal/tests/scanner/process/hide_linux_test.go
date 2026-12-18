package process_test

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"

	"github.com/telark/telark/services/discovery/internal/scanner/process"
)

const root = 0

func TestAChildCannotReadTheEnvironment(t *testing.T) {
	environ := fmt.Sprintf("/proc/%d/environ", os.Getpid())
	if err := exec.CommandContext(t.Context(), "cat", environ).Run(); err != nil {
		t.Fatalf("a child can't read it before either: %v", err)
	}
	if err := process.Hide(); err != nil {
		t.Fatal(err)
	}
	dumpable, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_GET_DUMPABLE, 0, 0)
	if errno != 0 || dumpable != 0 {
		t.Fatalf("dumpable = %d (%v)", dumpable, errno)
	}
	if os.Getuid() == root {
		t.Skip("root reads every process")
	}
	if err := exec.CommandContext(t.Context(), "cat", environ).Run(); err == nil {
		t.Fatal("a child read the environment")
	}
	// What the scanner and its runtime read of their own.
	if _, err := os.ReadFile("/proc/self/cgroup"); err != nil {
		t.Fatal(err)
	}
	if runtime.GOMAXPROCS(0) < 1 || os.Getenv("PATH") == "" {
		t.Fatal("the process lost its own view")
	}
}
