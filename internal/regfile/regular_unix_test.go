//go:build unix

package regfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// TestW94_RegularChecksACallersOwnOpen: Regular hands back a regular file as
// it was opened, allocating nothing for the check, passes an open's own error
// through, and closes and refuses a named pipe and a directory as Open does,
// with a *fs.PathError that names the file. Break: return f unchecked.
func TestW94_RegularChecksACallersOwnOpen(t *testing.T) {
	dir := t.TempDir()
	file, pipe := filepath.Join(dir, "f"), filepath.Join(dir, "p")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := Regular(os.OpenFile(file, os.O_CREATE|os.O_WRONLY|syscall.O_NONBLOCK, 0o600))
	if err != nil {
		t.Fatalf("Regular(a regular file) = %v", err)
	}
	if n := testing.AllocsPerRun(100, func() { _, _ = Regular(f, nil) }); n != 0 {
		t.Errorf("the check allocates %v times, want 0", n)
	}
	if _, err := f.WriteString("x"); err != nil {
		t.Errorf("a write to the file handed back: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Error(err)
	}
	if f, err := Regular(os.OpenFile(filepath.Join(dir, "none"), os.O_WRONLY|syscall.O_NONBLOCK, 0)); f != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Regular(a missing file) = %v, %v; want the open's fs.ErrNotExist", f, err)
	}
	for path, flag := range map[string]int{pipe: os.O_RDWR, dir: os.O_RDONLY} {
		opened, oerr := os.OpenFile(path, flag|syscall.O_NONBLOCK, 0)
		if oerr != nil {
			t.Fatal(oerr)
		}
		var pe *fs.PathError
		if got, err := Regular(opened, nil); got != nil || !errors.Is(err, ErrNotRegular) || !errors.As(err, &pe) || pe.Path != path {
			t.Errorf("Regular(%s) = %v, %v; want ErrNotRegular naming it", path, got, err)
		}
		if err := opened.Close(); !errors.Is(err, os.ErrClosed) {
			t.Errorf("%s was left open: Close = %v", path, err)
		}
	}
}
