//go:build unix

package verify

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestW94_AFIFOProjectFileEndsItsReadAtOnce: a named pipe at the project
// index, the checkpoints or the passed file is a file that does not read, at
// once: every one is read by a hook, which would wait with the open for a
// writer. Break: open one with os.Open.
func TestW94_AFIFOProjectFileEndsItsReadAtOnce(t *testing.T) {
	for name, read := range map[string]func(string) error{
		"index":       func(p string) error { _, err := ReadIndex(p); return err },
		"checkpoints": func(p string) error { _, err := ReadCheckpoints(p); return err },
		"passed":      func(p string) error { _, err := ReadPassed(p); return err },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "p.json")
			if err := syscall.Mkfifo(path, 0o600); err != nil {
				t.Fatal(err)
			}
			// Wakes a read still waiting in the pipe's open, so a red run ends.
			t.Cleanup(func() {
				if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
					w.Close() //nolint:errcheck // only wakes a waiting reader
				}
			})
			got := make(chan error, 1)
			go func() { got <- read(path) }()
			select {
			case err := <-got:
				if !errors.Is(err, regfile.ErrNotRegular) {
					t.Errorf("the read = %v, want ErrNotRegular", err)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("the read had not returned after 2s: it waits on the named pipe for a writer")
			}
		})
	}
}
