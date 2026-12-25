//go:build unix

package treestate

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestW94_AFIFOInAFoldersPlaceEndsItsListingAtOnce: a named pipe put where a
// folder was, between the walk's sight of it and its open, is refused at the
// open: the walk's deadline is read between batches and could not have ended
// a wait there. Break: open the folder with os.Open.
func TestW94_AFIFOInAFoldersPlaceEndsItsListingAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pkg")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	// Wakes a listing still waiting in the pipe's open, so a red run ends.
	t.Cleanup(func() {
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
	w := &walker{deadline: time.Now().Add(time.Hour), now: time.Now, maxDir: MaxDirEntries}
	got := make(chan error, 1)
	go func() { _, err := w.list(path); got <- err }()
	select {
	case err := <-got:
		if !errors.Is(err, regfile.ErrNotDir) {
			t.Errorf("list(a named pipe) = %v, want ErrNotDir", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the listing had not returned after 2s: it waits on the named pipe for a writer")
	}
}
