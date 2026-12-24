//go:build unix

package steer

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// TestW7C_M1_AFIFOTranscriptDoesNotHoldTheStop: the transcript's path is the
// payload's, and a named pipe there held the plain open until a writer came:
// the deadline is looked at once a line, and no line is read before the open
// returns. The scan returns at once, nothing found and the read not complete,
// which the Stop takes as a transcript it could not read; a regular file at
// the same path is opened and read as before, an empty one as holding no
// record. Break: open with os.Open in ScanTranscript.
func TestW7C_M1_AFIFOTranscriptDoesNotHoldTheStop(t *testing.T) {
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe.jsonl")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatalf("mkfifo %s: %v", pipe, err)
	}
	// Wakes a read still waiting in the pipe's open, so a red run ends.
	t.Cleanup(func() {
		if w, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
	now := time.Now()
	needles := []Needle{{Text: "a note", At: now}}
	var found []bool
	complete := true
	done := make(chan struct{})
	go func() {
		found, complete = ScanTranscript(pipe, "", needles, DefaultScanLimits(now))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ScanTranscript had not returned after 2s: it waits on the named pipe for a writer")
	}
	if len(found) != 1 || found[0] || complete {
		t.Errorf("a named pipe: found %v, complete %v; want [false], false", found, complete)
	}

	file := filepath.Join(dir, "transcript.jsonl")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if found, complete := ScanTranscript(file, "", needles, DefaultScanLimits(now)); len(found) != 1 || found[0] || complete {
		t.Errorf("an empty regular file: found %v, complete %v; want [false], false", found, complete)
	}
}
