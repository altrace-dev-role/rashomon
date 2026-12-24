//go:build unix

package pgraph

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestW8A3_P3_TheWalkNeverOpensAPipeBehindALink: the walk now reads the
// file a link named like source points at, and it must still never open a
// pipe, which with no writer would hold the hook forever: a link to one
// counts by its name, as the pipe itself does (TestPW1b_TheWalkNeverOpensAPipe).
// Break: hash whatever a link names, and this times out.
func TestW8A3_P3_TheWalkNeverOpensAPipeBehindALink(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/m\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("pipe", filepath.Join(root, "x.go")); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := WalkDigest(context.Background(), root)
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("WalkDigest with a link to a pipe named x.go: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("WalkDigest opened the named pipe a link points at and waited on it")
	}
}
