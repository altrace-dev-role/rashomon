package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// TestW9_AHalfWrittenFileIsRemoved: a write that fails takes the part it left
// with it, so the next create makes the file anew instead of finding its name
// taken by one no reader can read. The failure here is a handle opened to
// read, over a part already at the name. Break: drop the Remove from
// fillExclusive, and the part stays.
func TestW9_AHalfWrittenFileIsRemoved(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileInstallMeta)
	const whole = "{\"install_id\":\"w9\"}\n"
	if err := os.WriteFile(path, []byte(whole[:5]), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := fillExclusive(f, path, []byte(whole)); err == nil {
		t.Fatal("premise: a write through a handle opened to read succeeded")
	}
	if err := f.Close(); !errors.Is(err, os.ErrClosed) {
		t.Errorf("closing the handle again = %v, want it closed already", err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the part is still at the name (%v), want it removed", err)
	}

	if err := createExclusive(path, []byte(whole)); err != nil {
		t.Fatalf("creating the file after the failed write = %v", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != whole {
		t.Errorf("the file reads %q, %v; want %q", b, err, whole)
	}
}

// TestW9_AFileThatWasWrittenWholeIsKept: only a failed write removes the file.
// One that lands is kept with its whole content, and so is one whose sync then
// fails, since a reader may hold it already. The pipe takes the write and
// refuses the sync, which no regular file does on demand.
func TestW9_AFileThatWasWrittenWholeIsKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileInstallKey)
	const whole = "whole\n"
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
	if err != nil {
		t.Fatal(err)
	}
	if err := fillExclusive(f, path, []byte(whole)); err != nil {
		t.Fatalf("fillExclusive = %v", err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close() //nolint:errcheck // read by nothing
	if err := fillExclusive(w, path, []byte(whole)); err == nil {
		t.Log("a pipe took the sync here, so a failed sync was not tried")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != whole {
		t.Errorf("the file reads %q, %v; want %q kept", b, err, whole)
	}
}
