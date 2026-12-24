//go:build unix

package directive

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// atOnce runs read and fails the row if it has not returned in two seconds:
// a read that waits on a pipe or reads a device without end holds a hook.
func atOnce(t *testing.T, name string, read func() error) error {
	t.Helper()
	var err error
	done := make(chan struct{})
	go func() { err = read(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("%s had not returned after 2s", name)
	}
	return err
}

// readers are the package's reads of a transcript path, each by its error.
func readers(path string) map[string]func() error {
	return map[string]func() error{
		"LastBoundary":     func() error { _, _, err := LastBoundary(path, ctx1Cap); return err },
		"LastBoundaryTail": func() error { _, _, err := LastBoundaryTail(path); return err },
		"ReadAt":           func() error { _, err := ReadAt(path, ctx1Cap); return err },
		"ReadTyped":        func() error { _, _, err := ReadTyped(path, ctx1Cap); return err },
	}
}

// TestW8A4_ANamedPipeTranscriptIsRefusedAtOnce: a named pipe at the
// transcript's path, with no writer, is refused by every read of it and
// holds none. Break: open the path with os.Open, and each read waits for a
// writer until the row gives up.
func TestW8A4_ANamedPipeTranscriptIsRefusedAtOnce(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "s.jsonl")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	t.Cleanup(func() {
		if w, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close() //nolint:errcheck // only wakes a waiting reader
		}
	})
	for name, read := range readers(pipe) {
		if err := atOnce(t, name, read); !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("%s of a named pipe = %v, want %v", name, err, regfile.ErrNotRegular)
		}
	}
}

// TestW8A4_ADeviceTranscriptIsRefusedAtOnce: /dev/zero reports a size of 0,
// under any cap, and never ends. Break: judge the cap by the size alone, and
// the forward reads go on for as long as the device gives bytes.
func TestW8A4_ADeviceTranscriptIsRefusedAtOnce(t *testing.T) {
	const dev = "/dev/zero"
	if fi, err := os.Stat(dev); err != nil || fi.Mode().IsRegular() {
		t.Skipf("%s is not a device here: %v", dev, err)
	}
	for name, read := range readers(dev) {
		if err := atOnce(t, name, read); !errors.Is(err, regfile.ErrNotRegular) {
			t.Errorf("%s of %s = %v, want %v", name, dev, err, regfile.ErrNotRegular)
		}
	}
}

// TestW8A4_ATranscriptThatGrowsPastTheCapIsTooLarge: the size at the open is
// a snapshot, and a transcript is appended to while it is read. The read
// that would pass the cap is ErrTooLarge, with no byte past the cap handed
// out. Break: read the open file with no cap on the read itself.
func TestW8A4_ATranscriptThatGrowsPastTheCapIsTooLarge(t *testing.T) {
	path := writeTranscript(t, `{"type":"system","uuid":"s1"}`)
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	limit := fi.Size() + 4
	f, err := openCapped(path, limit)
	if err != nil {
		t.Fatalf("openCapped of a file under its cap: %v", err)
	}
	defer f.Close()
	w, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.WriteString(`{"type":"system","uuid":"s2"}` + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(f)
	if err != ErrTooLarge || int64(len(b)) > limit {
		t.Errorf("read of a file grown past its cap of %d: %d bytes, %v; want at most the cap and ErrTooLarge", limit, len(b), err)
	}
	if _, err := openCapped(path, limit); err != ErrTooLarge {
		t.Errorf("openCapped of a file over its cap = %v, want ErrTooLarge", err)
	}
}
