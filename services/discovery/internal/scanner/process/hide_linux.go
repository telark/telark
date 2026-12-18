package process

import "syscall"

// Hide makes the process non-dumpable: Trivy runs as the same user and could otherwise read the signing key and the
// Valkey password in /proc/<pid>/environ. The kernel turns it back on for Trivy itself when it starts.
func Hide() error {
	if _, _, errno := syscall.RawSyscall(syscall.SYS_PRCTL, syscall.PR_SET_DUMPABLE, notDumpable, unused); errno != success {
		return errno
	}
	return nil
}
