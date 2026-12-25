//go:build unix

package spend

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// pipeAt makes a named pipe at path. Its cleanup opens the write end without
// blocking, which lets a read still waiting in the pipe's open go on to end
// of file, so a red run leaves no goroutine parked in open(2).
func pipeAt(t *testing.T, path string) {
	t.Helper()
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatalf("mkfifo %s: %v", path, err)
	}
	t.Cleanup(func() {
		if w, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
}

// endsWithin runs read and fails the test if it has not returned within two
// seconds: an open of a named pipe with no writer waits for one. read must
// not call t; its results are read only after it returns.
func endsWithin(t *testing.T, read func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { read(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the read had not returned after 2s: it waits on the named pipe for a writer")
	}
}

// TestSRR1_ATranscriptThatIsANamedPipeIsNotWaitedOn: a transcript is listed,
// then opened, and a path that is a named pipe by then held `rashomon spend`
// in the open for a writer that never came (os.Open). The scan's read
// refuses it at the open, so the file is counted among those not read to the
// end, as one that cannot be opened is, and the summary still ends. Break:
// open the transcript with os.Open.
func TestSRR1_ATranscriptThatIsANamedPipeIsNotWaitedOn(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "sess.jsonl")
	pipeAt(t, pipe)
	var sc *Scan
	var readErr, openErr error
	endsWithin(t, func() {
		sc, readErr = Read(&Found{Files: []TranscriptFile{{Path: pipe, Session: "sess", Main: pipe}}})
		openErr = readFile(&Scan{firstMS: make([]int64, 1), partial: make([]bool, 1)}, map[string]*Response{}, 0, TranscriptFile{Path: pipe})
	})
	if readErr != nil || sc.Unreadable != 1 || !sc.partial[0] || len(sc.Responses) != 0 {
		t.Errorf("Read over a named pipe = %+v, %v; want one file that could not be read to the end and no response", sc, readErr)
	}
	if !errors.Is(openErr, regfile.ErrNotRegular) {
		t.Errorf("the transcript's open = %v, want ErrNotRegular", openErr)
	}
}

// TestSRR1_AMainTranscriptThatIsANamedPipeHasNoFinalWords: the join opens a
// main transcript again for its turns' final words. A named pipe there has
// none, as a file that cannot be opened has none, and is not waited on.
// Break: open it with os.Open.
func TestSRR1_AMainTranscriptThatIsANamedPipeHasNoFinalWords(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "sess.jsonl")
	pipeAt(t, pipe)
	words := -1
	endsWithin(t, func() { words = len(finalTextsOfFile(pipe, map[string]bool{"p1": true})) })
	if words != 0 {
		t.Errorf("a named pipe gave %d turns' final words, want none", words)
	}
}
