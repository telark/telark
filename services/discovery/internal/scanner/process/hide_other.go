//go:build !linux

package process

// Hide does nothing: the scanner only runs on Linux, and elsewhere the repository only builds and tests it.
func Hide() error { return nil }
