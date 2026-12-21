//go:build unix

package regfile

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// The rows of ReadNoLink (OWED:4575, the ignore-file open) that need a
// link or a named pipe. The pgraph module's readCapped is its twin there
// (readcapped_test.go), without O_NOFOLLOW.

// TestOWE5_ReadNoLinkReadsARegularFileWhole: a regular file under the cap
// comes back whole, and a missing name is the Lstat's fs.ErrNotExist.
// Break: drop the read, or lose the Lstat's error, and this fails.
func TestOWE5_ReadNoLinkReadsARegularFileWhole(t *testing.T) {
	p := readCappedFile(t, 700)
	if b, err := ReadNoLink(p, 1<<20); err != nil || !bytes.Equal(b, bytes.Repeat([]byte("x"), 700)) {
		t.Errorf("ReadNoLink(a 700 byte file) = %d bytes, %v; want the 700 bytes", len(b), err)
	}
	if b, err := ReadNoLink(filepath.Join(t.TempDir(), "none"), 1<<20); b != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadNoLink(a missing name) = %d bytes, %v; want fs.ErrNotExist", len(b), err)
	}
}

// TestOWE5_ReadNoLinkRefusesALink: a link at the name, to a regular file,
// is refused before any open, and so is a link put at the name after the
// Lstat to the very file the Lstat found, which only O_NOFOLLOW refuses:
// os.SameFile on the far end would pass. Neither is fs.ErrNotExist, so
// gitFile reads neither as an absent file. Break: follow the link at
// either step, and this fails.
func TestOWE5_ReadNoLinkRefusesALink(t *testing.T) {
	target := readCappedFile(t, 10)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if b, err := ReadNoLink(link, 1<<20); b != nil || !errors.Is(err, ErrNotRegular) {
		t.Errorf("ReadNoLink(a link to a regular file) = %d bytes, %v; want ErrNotRegular", len(b), err)
	}
	lfi, err := os.Lstat(target)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := readNoLinkAt(link, 1<<20, lfi); b != nil || err == nil || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("readNoLinkAt(a link put at the name after the Lstat) = %d bytes, %v; want a refusal, not fs.ErrNotExist", len(b), err)
	}
}

// TestOWE5_ReadNoLinkRefusesAFileSwappedIn: given the Lstat of one file,
// another file at the name is refused as ErrReplaced, and so is a name gone
// by the open, never as fs.ErrNotExist, so gitFile does not read the race
// as an absent file. Break: drop the os.SameFile check, or pass the open's
// not-exist through, and this fails.
func TestOWE5_ReadNoLinkRefusesAFileSwappedIn(t *testing.T) {
	first, second := readCappedFile(t, 10), readCappedFile(t, 10)
	lfi, err := os.Lstat(first)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := readNoLinkAt(second, 1<<20, lfi); b != nil || !errors.Is(err, ErrReplaced) {
		t.Errorf("readNoLinkAt(another file than the Lstat found) = %d bytes, %v; want ErrReplaced", len(b), err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	if b, err := readNoLinkAt(gone, 1<<20, lfi); b != nil || !errors.Is(err, ErrReplaced) || errors.Is(err, fs.ErrNotExist) {
		t.Errorf("readNoLinkAt(a name gone by the open) = %d bytes, %v; want ErrReplaced, not fs.ErrNotExist", len(b), err)
	}
}

// TestOWE5_ReadNoLinkRefusesANamedPipeAtOnce: a named pipe at the name is
// refused by the Lstat, before any open could wait for a writer.
func TestOWE5_ReadNoLinkRefusesANamedPipeAtOnce(t *testing.T) {
	cappedWithin(t, "ReadNoLink", func(p string) error {
		b, err := ReadNoLink(p, 1<<20)
		if b != nil {
			t.Errorf("ReadNoLink returned %d bytes of a named pipe", len(b))
		}
		return err
	})
}

// TestOWE5_ReadNoLinkRefusesOverItsCap: a file one byte over max is refused
// with no byte, as an over-cap refusal that names the path.
func TestOWE5_ReadNoLinkRefusesOverItsCap(t *testing.T) {
	p := readCappedFile(t, 11)
	b, err := ReadNoLink(p, 10)
	if b != nil {
		t.Errorf("ReadNoLink(11 bytes, max 10) returned %d bytes", len(b))
	}
	wantOverCap(t, err, p, 10, 11)
}
