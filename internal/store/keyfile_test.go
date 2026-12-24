package store

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// TestCRIT23_OpenExistingNeverMakesAKey: a store whose install.key is gone is
// ErrNoKey and gets no new one, since what it holds is digested under the old;
// with the key back it opens under that key.
func TestCRIT23_OpenExistingNeverMakesAKey(t *testing.T) {
	root := t.TempDir()
	st, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, FileInstallKey)
	was, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenExisting(root); !errors.Is(err, ErrNoKey) {
		t.Errorf("OpenExisting with no key: %v, want ErrNoKey", err)
	}
	if _, err := os.Lstat(path); err == nil {
		t.Error("OpenExisting made a key")
	}
	if err := os.WriteFile(path, was, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := OpenExisting(root)
	if err != nil || !bytes.Equal(again.Key(), st.Key()) || again.InstallID() != st.InstallID() {
		t.Errorf("OpenExisting with the key back: %v; want the same store", err)
	}
}

// TestCRIT23_AKeyIsNeverALink: a link at install.key is refused and left, to
// a file that holds a key and to nothing alike. The second was read as no key
// and could not be made over, so the open called itself until the stack ran
// out.
func TestCRIT23_AKeyIsNeverALink(t *testing.T) {
	good := filepath.Join(t.TempDir(), "k")
	if err := os.WriteFile(good, []byte(strings.Repeat("ab", keyLen)+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, to := range map[string]string{"to a key": good, "to nothing": filepath.Join(t.TempDir(), "none")} {
		root := t.TempDir()
		if err := os.Symlink(to, filepath.Join(root, FileInstallKey)); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(root); !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("%s: Open = %v, want ErrNotRegular", name, err)
		}
		if _, err := HarnessKey(root); !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("%s: HarnessKey = %v, want ErrNotRegular", name, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a key was made at the far end of a link")
	}
}

// TestCRIT23_SecretKeyLeavesWhatItCannotRead: a key is made where nothing is,
// 0600, and read back after; a file there that is no such key is an error
// that names it, and holds what it held.
func TestCRIT23_SecretKeyLeavesWhatItCannotRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k")
	key, err := SecretKey(path, 32)
	if err != nil || len(key) != 32 {
		t.Fatalf("SecretKey = %d bytes, %v", len(key), err)
	}
	if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the key's file: %v, %v; want mode 0600", fi, err)
	}
	if again, err := SecretKey(path, 32); err != nil || !bytes.Equal(again, key) {
		t.Errorf("the second read is another key, %v", err)
	}
	for _, held := range [][]byte{key[:31], {}, append(bytes.Clone(key), 'x'), bytes.Repeat([]byte{1}, maxKeyFileBytes+1)} {
		if err := os.WriteFile(path, held, 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := SecretKey(path, 32); err == nil || !strings.Contains(err.Error(), path) {
			t.Errorf("a %d-byte file: %v, want an error naming %s", len(held), err, path)
		}
		if now, err := os.ReadFile(path); err != nil || !bytes.Equal(now, held) {
			t.Errorf("a %d-byte file was changed to %d bytes, %v", len(held), len(now), err)
		}
	}
}

// TestCRIT23_APauseMarkerOverItsCapStillPauses: a marker over the cap does
// not read, and is the marker's own fault, so recording stays off and resume
// can remove it.
func TestCRIT23_APauseMarkerOverItsCapStillPauses(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, FileRecordingPaused)
	if err := os.WriteFile(path, bytes.Repeat([]byte("1"), maxPauseBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Paused(root); !errors.Is(err, regfile.ErrOverCap) || !MarkerUnreadable(root) {
		t.Errorf("Paused = %v, marker unreadable %v; want ErrOverCap and true", err, MarkerUnreadable(root))
	}
	if was, _, err := Resume(root, time.Now()); err != nil || !was {
		t.Errorf("Resume = %v, %v; want the pause ended", was, err)
	}
	if _, err := os.Lstat(path); err == nil {
		t.Error("Resume left the marker")
	}
}
