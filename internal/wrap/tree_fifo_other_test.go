//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package wrap

import "testing"

// mkfifo skips the test that asked for a named pipe: this system's syscall
// package makes none (tree_fifo_unix_test.go holds the call).
func mkfifo(t *testing.T, path string) {
	t.Helper()
	t.Skipf("no named pipe can be made at %s on this system", path)
}
