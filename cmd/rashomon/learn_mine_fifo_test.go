//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
	"github.com/altrace-dev-role/rashomon/internal/xray"
)

// A named pipe where a transcript was listed is not waited on: the head that
// names the session is read from a regular file only. Break: open it with
// os.Open, which waits for a writer.
func TestLearnMine_AFIFOTranscriptIsNotWaitedOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s1.jsonl")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("mkfifo %s: %v", path, err)
	}
	t.Cleanup(func() {
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
	src := sourceOf(xray.File{Path: path, Reader: readers.All()[0]})
	done := make(chan struct{})
	go func() {
		src.Read(strings.NewReader(""), func(trace.Step) {}) //nolint:errcheck // only its return is asked for
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the read had not returned after 2s: it waits on the named pipe for a writer")
	}
}
