//go:build unix

package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// w9Read is one reader of a small file of the store: the file's path, and a
// read that says how its answer is wrong, or nil where it is right.
type w9Read struct {
	name, path string
	read       func() error
}

// w9Table is a table's file name: the prefix and 16 hex digits.
const w9Table = FileTreeStatePrefix + "0123456789abcdef"

// w9Is is nil where err is want, and says what it was otherwise.
func w9Is(err, want error) error {
	if errors.Is(err, want) {
		return nil
	}
	return fmt.Errorf("error %v, want %v", err, want)
}

// w9Not is nil where a yes-or-no reader said no.
func w9Not(yes bool) error {
	if yes {
		return errors.New("read as there, want it refused")
	}
	return nil
}

// w9Run is a store with the session s1's run directory made.
func w9Run(t *testing.T) (st *Store, run string) {
	t.Helper()
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	run = st.RunDir("s1")
	if err := os.MkdirAll(run, 0o700); err != nil {
		t.Fatal(err)
	}
	return st, run
}

// w9PipeReads is every reader below over a named pipe at its file's name, and
// the refusal each is to give.
func w9PipeReads(st *Store, run, tmp string) []w9Read {
	root := st.Root()
	return []w9Read{
		{"ReserveOverlay", filepath.Join(run, FileOverlayBytes), func() error { return w9Is(st.ReserveOverlay("s1", 1), ErrOverlayCounter) }},
		{"RecordScopeMarker", filepath.Join(root, FileRecordScope), func() error {
			scope, err := RecordScopeMarker(root)
			if scope != RecordScopeV4 {
				return fmt.Errorf("scope %q, want v4", scope)
			}
			return w9Is(err, regfile.ErrNotRegular)
		}},
		{"SessionContentMarker", filepath.Join(root, FileSessionContent), func() error { return w9Not(SessionContentMarker(root)) }},
		{"SteerDisclosureMarker", filepath.Join(root, FileSteerDisclosure), func() error {
			_, err := SteerDisclosureMarker(root)
			return w9Is(err, regfile.ErrNotRegular)
		}},
		{"ReadBodies", filepath.Join(root, FileBodies), func() error {
			_, _, err := ReadBodies(root)
			return w9Is(err, regfile.ErrNotRegular)
		}},
		{"copyBody", filepath.Join(tmp, "transcript.jsonl"), func() error {
			return w9Is(copyBody(filepath.Join(tmp, "transcript.jsonl"), 1, tmp, filepath.Join(tmp, "copy.jsonl")), regfile.ErrNotRegular)
		}},
		{"ChannelEvidence", st.evidencePath("Stop"), func() error {
			_, shadowed := st.ChannelEvidence("Stop")
			return w9Not(shadowed)
		}},
		{"NoSpecNoted", filepath.Join(run, FileSpecNone), func() error { return w9Not(st.NoSpecNoted("s1", "p1", "d1")) }},
		{"ReadTreeState", filepath.Join(run, w9Table), func() error {
			_, err := st.ReadTreeState("s1", w9Table, 64)
			return w9Is(err, regfile.ErrNotRegular)
		}},
		{"countLinesCapped", filepath.Join(run, FileCoverage), func() error {
			_, err := countLinesCapped(filepath.Join(run, FileCoverage), 8)
			return w9Is(err, regfile.ErrNotRegular)
		}},
		{"readLinesAt", filepath.Join(run, FileSpill), func() error {
			_, err := readLinesAt(filepath.Join(run, FileSpill))
			return w9Is(err, regfile.ErrNotRegular)
		}},
		{"ResolvedCap", filepath.Join(root, FileResolvedCap), func() error {
			_, _, err := st.ResolvedCap()
			return w9Is(err, regfile.ErrNotRegular)
		}},
	}
}

// TestW9_ANamedPipeAtASmallFileIsRefusedAtOnce: a named pipe with no writer at
// any of these names is refused at the open. A plain open waits for a writer,
// with the hook's turn behind it, and ReserveOverlay's with the run's records
// lock held. Break: turn any one of these opens back into os.Open's or
// os.ReadFile's, and its row has not returned in two seconds.
func TestW9_ANamedPipeAtASmallFileIsRefusedAtOnce(t *testing.T) {
	st, run := w9Run(t)
	for _, c := range w9PipeReads(st, run, t.TempDir()) {
		t.Run(c.name, func(t *testing.T) {
			fifoAt(t, c.path)
			var wrong error
			returnsWithin(t, 2*time.Second, func() { wrong = c.read() })
			if wrong != nil {
				t.Errorf("%s over a named pipe: %v", c.name, wrong)
			}
		})
	}
}

// w9Capped is one reader with a bound on what it reads: content that it takes,
// the bound, and whether it took what is there now.
type w9Capped struct {
	name, path, content string
	max                 int
	took                func() (bool, error)
	refusal             error // nil for a reader that gives no error
}

func w9CappedReads(st *Store, run string) []w9Capped {
	root := st.Root()
	return []w9Capped{
		{"ReserveOverlay", filepath.Join(run, FileOverlayBytes), "7", maxOverlayCounterBytes, func() (bool, error) {
			err := st.ReserveOverlay("s1", 0)
			return err == nil, err
		}, ErrOverlayCounter},
		{"RecordScopeMarker", filepath.Join(root, FileRecordScope), RecordScopeV5, maxMarkerBytes, func() (bool, error) {
			scope, err := RecordScopeMarker(root)
			return scope == RecordScopeV5, err
		}, regfile.ErrOverCap},
		{"SessionContentMarker", filepath.Join(root, FileSessionContent), "1", maxMarkerBytes, func() (bool, error) {
			return SessionContentMarker(root), nil
		}, nil},
		{"SteerDisclosureMarker", filepath.Join(root, FileSteerDisclosure), "3", maxMarkerBytes, func() (bool, error) {
			n, err := SteerDisclosureMarker(root)
			return n == 3, err
		}, regfile.ErrOverCap},
		{"ReadBodies", filepath.Join(root, FileBodies), `{"max_bytes":5,"projects":["p"]}`, maxBodiesSettingBytes, func() (bool, error) {
			set, ok, _ := ReadBodies(root)
			return ok && set.MaxBytes == 5, nil
		}, nil},
		{"ChannelEvidence", st.evidencePath("Stop"), "2.1.0", maxEvidenceMarker, func() (bool, error) {
			version, _ := st.ChannelEvidence("Stop")
			return version == "2.1.0", nil
		}, nil},
		{"ReadTreeState", filepath.Join(run, w9Table), "table", 32, func() (bool, error) {
			b, err := st.ReadTreeState("s1", w9Table, 32)
			return len(b) == 32, err
		}, regfile.ErrOverCap},
		{"ResolvedCap", filepath.Join(root, FileResolvedCap), "1024\n", maxResolvedCapBytes, func() (bool, error) {
			c, ok, err := st.ResolvedCap()
			return ok && c.Bytes == 1024, err
		}, regfile.ErrOverCap},
	}
}

// TestW9_ASmallFileOverItsCapIsRefused: each reader takes a file of exactly
// its bound and refuses the same content with one more space after it, content
// that reads as well as the first for any reader that does not ask its size.
// Break: read any one of these files whole, and the longer file is taken.
func TestW9_ASmallFileOverItsCapIsRefused(t *testing.T) {
	st, run := w9Run(t)
	for _, c := range w9CappedReads(st, run) {
		t.Run(c.name, func(t *testing.T) {
			at := c.content + strings.Repeat(" ", c.max-len(c.content))
			for _, content := range []string{at, at + " "} {
				if err := os.WriteFile(c.path, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
				took, err := c.took()
				over := len(content) > c.max
				if took == over || !over && err != nil {
					t.Errorf("a file of %d bytes, bound %d: taken %v, %v", len(content), c.max, took, err)
				}
				if over && c.refusal != nil && !errors.Is(err, c.refusal) {
					t.Errorf("a file over its bound = %v, want %v", err, c.refusal)
				}
			}
		})
	}
}

// TestW9_ARefusedOverlayCounterIsLeftAsItWas: a counter over its bound is not
// a full journal and not a zero: the reservation writes nothing over it and
// leaves no marker, and once a counter that reads is there the run reserves.
func TestW9_ARefusedOverlayCounterIsLeftAsItWas(t *testing.T) {
	st, run := w9Run(t)
	path := filepath.Join(run, FileOverlayBytes)
	over := "7" + strings.Repeat(" ", maxOverlayCounterBytes)
	if err := os.WriteFile(path, []byte(over), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.ReserveOverlay("s1", 1); !errors.Is(err, ErrOverlayCounter) {
		t.Errorf("a reservation over an overlong counter = %v, want ErrOverlayCounter", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != over || st.OverlayFull("s1") {
		t.Errorf("the refusal left the counter at %q (%v), full %v; want it as it was and not full", b, err, st.OverlayFull("s1"))
	}
	if err := os.WriteFile(path, []byte("7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.ReserveOverlay("s1", 1); err != nil {
		t.Errorf("the reservation after it = %v, want nil", err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "8\n" {
		t.Errorf("the counter reads %q (%v), want 8", b, err)
	}
}

// TestW9_ANoSpecMarkerOverItsCapIsNoMarker: a marker that is well formed and
// names this turn is taken at specNoneMaxBytes and is none one byte past it.
func TestW9_ANoSpecMarkerOverItsCapIsNoMarker(t *testing.T) {
	st, _ := w9Run(t)
	fixed := len("none\n") + len("\nd1\n")
	for size, want := range map[int]bool{specNoneMaxBytes: true, specNoneMaxBytes + 1: false} {
		turn := strings.Repeat("p", size-fixed)
		if err := st.NoteNoSpec("s1", turn, "d1"); err != nil {
			t.Fatal(err)
		}
		if got := st.NoSpecNoted("s1", turn, "d1"); got != want {
			t.Errorf("a marker of %d bytes, bound %d: noted %v, want %v", size, specNoneMaxBytes, got, want)
		}
	}
}

// TestW9_APresizeCountStopsAtItsLimit: the count of a file's lines is the
// limit at most, and a transcript copy is the size it was checked at, however
// long the file has grown.
func TestW9_APresizeCountStopsAtItsLimit(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "lines"), filepath.Join(dir, "copy")
	if err := os.WriteFile(src, []byte("a\nb\nc\nd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for limit, want := range map[int]int{3: 3, 4: 4, 9: 4} {
		if n, err := countLinesCapped(src, limit); n != want || err != nil {
			t.Errorf("countLinesCapped to %d = %d, %v; want %d", limit, n, err, want)
		}
	}
	if err := copyBody(src, 4, dir, dst); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "a\nb\n" {
		t.Errorf("a copy checked at 4 bytes reads %q (%v), want the first 4", b, err)
	}
}
