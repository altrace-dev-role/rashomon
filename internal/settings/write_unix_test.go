//go:build unix

package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestW8A4_TheWriteSideReadsOfANamedPipeReturnAtOnce (W8-A4): ReadState,
// Write and Remove read the file again through os.ReadFile, past the capped
// read Load makes, so a named pipe at the path held watch and detach in
// their open. Each returns at once with an error of the not-regular class,
// and neither writes nor removes anything. Break: read with os.ReadFile in
// any of the three.
func TestW8A4_TheWriteSideReadsOfANamedPipeReturnAtOnce(t *testing.T) {
	calls := map[string]func(p string) error{
		"ReadState": func(p string) error { _, _, err := ReadState(p); return err },
		"Write":     func(p string) error { return Write(p, nil, []byte("{}\n")) },
		"Remove":    func(p string) error { return Remove(p, nil) },
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			var err error
			p := filepath.Join(t.TempDir(), "settings.json")
			writeSafeReturnsInside(t, p, func(p string) { err = call(p) })
			if !errors.Is(err, regfile.ErrNotRegular) {
				t.Errorf("%s of a named pipe = %v; want an error of the not-regular class", name, err)
			}
			if fi, err := os.Lstat(p); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
				t.Errorf("%s: the pipe is no longer at its path (%v)", name, err)
			}
			if left, _ := filepath.Glob(filepath.Join(filepath.Dir(p), ".settings.json.rashomon-*")); len(left) != 0 {
				t.Errorf("%s left its temporary file behind: %v", name, left)
			}
		})
	}
}
