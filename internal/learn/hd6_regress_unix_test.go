//go:build unix

package learn

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// pipeAt makes a named pipe at path, its folder too, and skips the test where
// there are none.
func pipeAt(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Skip("no named pipes here:", err)
	}
}

// atOnce is what read returns, and the test's end where it has not returned
// in five seconds: a read that waits on a named pipe for a writer never does.
func atOnce[T any](t *testing.T, what string, read func() T) T {
	t.Helper()
	done := make(chan T, 1)
	go func() { done <- read() }()
	select {
	case v := <-done:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waited on a named pipe", what)
		panic("unreachable")
	}
}

// TestHD6_ANamedPipeAtAStateFileIsNeverWaitedOn (HD6-8): a named pipe at the
// path of a state file or of the manifest is refused as no regular file, at
// once, by the verbs' Open and by the read-only one. Premise: a pipe with no
// writer. Break: a plain read, which holds the verb at the open for as long
// as no writer comes.
func TestHD6_ANamedPipeAtAStateFileIsNeverWaitedOn(t *testing.T) {
	for _, name := range append([]string{FileSum}, stateFiles...) {
		root := t.TempDir()
		pipeAt(t, keptPath(root, name))
		for how, try := range map[string]func() error{
			"Open":         func() error { _, err := Open(root, project, t0); return err },
			"OpenReadOnly": func() error { _, err := OpenReadOnly(root, project); return err },
		} {
			if err := atOnce(t, how+" with a pipe at "+name, try); !errors.Is(err, regfile.ErrNotRegular) {
				t.Errorf("%s with a pipe at %s: err %v, want regfile.ErrNotRegular", how, name, err)
			}
		}
	}
}

// TestHD6_ANamedPipeAtTheKeyIsNeverWaitedOn (HD6-8): the learner's key is
// read through the same open. A pipe there is the verb's error at once, never
// taken for no key (ensureKey would then be asked to make one over it), and
// the prompt path reads it as no key: the state is unchecked and gives no
// lesson. Premise: a saved ledger whose key is swapped for a pipe.
func TestHD6_ANamedPipeAtTheKeyIsNeverWaitedOn(t *testing.T) {
	root := t.TempDir()
	lessonsAt(t, root, probationNpm)
	key := filepath.Join(root, DirLearn, FileKey)
	if err := os.Remove(key); err != nil {
		t.Fatalf("premise: the saved ledger has a key to swap: %v", err)
	}
	pipeAt(t, key)
	err := atOnce(t, "Open with a pipe at the key", func() error { _, err := Open(root, project, t1); return err })
	if !errors.Is(err, regfile.ErrNotRegular) {
		t.Errorf("Open with a pipe at the key: err %v, want regfile.ErrNotRegular", err)
	}
	type read struct {
		a   Active
		err error
	}
	got := atOnce(t, "ReadActive with a pipe at the key", func() read {
		a, err := ReadActive(root, project)
		return read{a, err}
	})
	if got.err != nil || got.a.Unchecked != UncheckedSignature || len(got.a.Lessons) != 0 {
		t.Errorf("ReadActive with a pipe at the key: %+v, err %v; want the state unchecked and no lesson", got.a, got.err)
	}
	if fi, err := os.Lstat(key); err != nil || fi.Mode()&os.ModeNamedPipe == 0 {
		t.Errorf("the pipe at the key was replaced: %v", err)
	}
}

// TestHD6_UnchangedDoesNotReadANamedPipe (HD6-8): write asks of each state
// file whether it already holds its bytes, and a pipe at that path holds
// none: it is not read, and not waited on. Break: a plain read, which holds
// every save at the open.
func TestHD6_UnchangedDoesNotReadANamedPipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileLessons)
	pipeAt(t, path)
	if atOnce(t, "unchanged", func() bool { return unchanged(path, []byte("lessons\n")) }) {
		t.Error("a named pipe holds the bytes asked")
	}
}
