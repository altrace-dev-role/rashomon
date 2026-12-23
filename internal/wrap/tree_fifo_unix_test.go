//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package wrap

import (
	"syscall"
	"testing"
)

// mkfifo makes a named pipe at path. syscall.Mkfifo exists on these systems
// alone, so the call lives behind their build tag and the tests that use it
// still compile, and vet, for the others (tree_fifo_other_test.go).
func mkfifo(t *testing.T, path string) {
	t.Helper()
	must(t, syscall.Mkfifo(path, 0o600))
}
