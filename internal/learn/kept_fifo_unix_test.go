//go:build unix

package learn

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestLearnKept_AppendRowRefusesANamedPipeAtOnce(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, DirLearn, "widgets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(dir, FileEpisodes), 0o600); err != nil {
		t.Skip("no named pipes here:", err)
	}
	done := make(chan error, 1)
	go func() { done <- AppendRow(root, "widgets", FileEpisodes, []byte(`{"a":1}`)) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a named pipe took a row")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("AppendRow blocked on a named pipe")
	}
}
