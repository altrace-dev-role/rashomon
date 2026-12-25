//go:build unix

package store

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestW94_AFIFOAtASmallFileEndsTheWriteAtOnce: a named pipe at the name of a
// small file a hook writes is an error at once, whether no one reads the pipe
// (the open's own error) or someone does, where the open succeeds and only
// the check of what it opened refuses it. A write-only open without
// O_NONBLOCK waits for a reader, with the hook behind it. Break: open one of
// the four without noWait, or without onlyRegular.
func TestW94_AFIFOAtASmallFileEndsTheWriteAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := st.RunDir("s1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file  string
		write func() error
	}{
		{FileStaleArmed, func() error { return st.ArmStale("s1") }},
		{FileBriefingArmed, func() error { return st.ArmBriefing("s1") }},
		{FileSpecNone, func() error { return st.NoteNoSpec("s1", "p1", "digest") }},
		{FileProbe, func() error {
			return writeSmall(filepath.Join(dir, FileProbe), []byte("x\n"), func(*os.File) error { return nil })
		}},
	} {
		t.Run(c.file, func(t *testing.T) {
			path := filepath.Join(dir, c.file)
			fifoAt(t, path)
			var werr error
			returnsWithin(t, 2*time.Second, func() { werr = c.write() })
			if werr == nil {
				t.Error("a write to a named pipe no one reads succeeded")
			}
			r, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close() //nolint:errcheck // read-only
			returnsWithin(t, 2*time.Second, func() { werr = c.write() })
			if !errors.Is(werr, regfile.ErrNotRegular) {
				t.Errorf("a write to a named pipe with a reader = %v, want ErrNotRegular", werr)
			}
		})
	}
}

// TestW94_AFIFOLockWaitNoteEndsItsWriteAtOnce: the note is opened to read and
// write, which a named pipe allows, and the read of the wait noted before
// would then wait for good, under the lock. Break: open it without
// onlyRegular.
func TestW94_AFIFOLockWaitNoteEndsItsWriteAtOnce(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	fifoAt(t, filepath.Join(st.RunDir("s1"), FileLockWait))
	st.lockWaited.Store(int64(time.Second))
	returnsWithin(t, 2*time.Second, func() { st.noteLockWait("s1") })
}
