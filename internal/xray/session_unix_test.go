//go:build unix

package xray

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

// A session file is found, and read some time after. A named pipe standing at
// its path by then is not waited on for a writer that never comes, and is not
// read: the session is one that could not be read, and the page goes on.
func TestASessionFileThatIsAPipeByTheTimeItIsReadIsNotWaitedOn(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skipf("no named pipes here: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := LoadSession(File{Path: p, Reader: readers.All()[0]})
		done <- err
	}()
	select {
	case err := <-done:
		if !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("LoadSession of a named pipe: %v, want it refused as no regular file", err)
		}
	case <-time.After(10 * time.Second):
		// Let the open go, so the test's own goroutine does not outlive it.
		if w, err := os.OpenFile(p, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only to release the reader
		}
		t.Fatal("LoadSession waited on a named pipe")
	}

	// LoadSessions counts it as unread and reads the rest.
	ss, unread := LoadSessions([]File{{Path: p, Reader: readers.All()[0]}})
	if len(ss) != 0 || unread != 1 {
		t.Errorf("read %d sessions, %d unread; want none read and the pipe counted as unread", len(ss), unread)
	}
}
