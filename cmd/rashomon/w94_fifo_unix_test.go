//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestPreToolPR_AFIFOBodyFileIsNoText: a pull request's body file that is a
// named pipe is no text, at once: the call waits behind this read. A regular
// file reads as before, cut at boundaryTextMax. Break: open it with os.Open.
func TestPreToolPR_AFIFOBodyFileIsNoText(t *testing.T) {
	dir := t.TempDir()
	cbFifoAt(t, filepath.Join(dir, "pipe.md"))
	got := make(chan string, 1)
	go func() { got <- bodyFile("pipe.md", dir) }()
	select {
	case s := <-got:
		if s != "" {
			t.Errorf("a named pipe read as %q, want no text", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("bodyFile had not returned after 2s: it waits on the named pipe for a writer")
	}
	if err := os.WriteFile(filepath.Join(dir, "body.md"), []byte(strings.Repeat("b", boundaryTextMax+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := bodyFile("body.md", dir); len(s) != boundaryTextMax {
		t.Errorf("a body one byte over the cap reads as %d bytes, want %d", len(s), boundaryTextMax)
	}
}

// TestUnitBrief_AFIFOFileIsAMissAtOnce: a named pipe at a unit brief's name is
// a miss, at once: the post hook of the unit's first edit waits behind this
// read. Break: open it with os.Open.
func TestUnitBrief_AFIFOFileIsAMissAtOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.json")
	cbFifoAt(t, path)
	got := make(chan error, 1)
	go func() { _, _, err := readUnitBrief(path); got <- err }()
	select {
	case err := <-got:
		if !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("readUnitBrief(a named pipe) = %v, want ErrNotRegular", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("readUnitBrief had not returned after 2s: it waits on the named pipe for a writer")
	}
}
