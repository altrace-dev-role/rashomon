//go:build unix

package recap

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// fifoAt makes a named pipe at path; its cleanup wakes a read still waiting
// in the pipe's open (internal/store's regular_test.go has the twin).
func fifoAt(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("mkfifo %s: %v", path, err)
	}
	t.Cleanup(func() {
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
}

// returnsWithin fails the test if read has not returned within d. read must
// not call t.
func returnsWithin(t *testing.T, d time.Duration, read func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { read(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("the read had not returned after %v: it waits on the named pipe for a writer", d)
	}
}

// A named pipe at recap.json returns at once with an error, which every
// caller takes as a fresh state; the writers then replace it.
func TestSRR1_AFIFOStateFileReadsAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), StateFileName)
	fifoAt(t, path)
	var err error
	returnsWithin(t, 2*time.Second, func() { _, err = readState(path) })
	if err == nil {
		t.Error("readState on a named pipe read as a state; want an error")
	}
}

// TestW7A2b_L1_AFIFOStateFileDoesNotHoldStatus: `rashomon status` reads
// recap.json too, and read it with a plain ReadFile, which waits in a named
// pipe's open for a writer that never comes. It returns at once with an
// error, which status prints as a state it could not read.
// Break: read with os.ReadFile in Status.
func TestW7A2b_L1_AFIFOStateFileDoesNotHoldStatus(t *testing.T) {
	root := t.TempDir()
	fifoAt(t, statePath(root))
	var evaluated bool
	var err error
	returnsWithin(t, 2*time.Second, func() { evaluated, _, _, err = Status(root) })
	if err == nil || evaluated {
		t.Errorf("Status on a named pipe: evaluated %v, err %v; want an error", evaluated, err)
	}
}
