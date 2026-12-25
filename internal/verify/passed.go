package verify

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// When a project's test command read from the names of its files first
// passed (card PYGATE1) is a file of its own beside the project index, not
// a key in it, for the checkpoints' reason (INDEX-POINTER-FILE1): alpha.1
// reads the index with DisallowUnknownFields, so a key there would make it
// rebuild the index and lose the learned gates. Until the file names a
// pass, the Stop judges no gate for such a command (InferredGate.Pending):
// a manifest does not say that the project's test tool is installed. A
// missing or unreadable file reads as no pass, so the command goes back to
// not yet required, the side a build with no such gate is on.
const (
	// PassedDir is the directory of passed files within DirName, one per
	// project, named as the index files are (baseline.FileName), so
	// IsIndexFile names its files and their replacements too.
	PassedDir = "passed"
	// MaxPassedBytes caps the file on read and on write: one integer fits
	// in it many times over.
	MaxPassedBytes = 1 << 10
)

// Passed is when a run bound to a project's test command read from the
// names of its files first passed, as the Stop that saw it wrote it.
type Passed struct {
	FirstMS int64 `json:"first_pass_unix_ms"`
}

// PassedPath is the passed file of projectKey under the store root:
// <root>/verify/passed/<name>, name as IndexPath's.
func PassedPath(root, projectKey string) string {
	return filepath.Join(root, DirName, PassedDir, baseline.FileName(projectKey))
}

// ReadPassed reads the passed file at path as ReadCheckpoints reads its
// file: a missing file is (nil, nil); a file over MaxPassedBytes, one that
// cannot be read, and one that is not one JSON value are (nil, error); a
// key it does not name is read and dropped.
func ReadPassed(path string) (*Passed, error) {
	f, err := regfile.Open(path) // a named pipe is an error, not a wait
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	// One byte past the cap, so that a file over it is seen to be.
	lr := &io.LimitedReader{R: f, N: MaxPassedBytes + 1}
	dec := json.NewDecoder(lr)
	var p Passed
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("verify: passed %s: %w", path, err)
	}
	// Token reads to the end, so lr.N is final after it.
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("verify: passed %s: data after its one value", path)
	}
	if lr.N == 0 {
		return nil, fmt.Errorf("verify: passed %s is over its %d-byte cap", path, MaxPassedBytes)
	}
	return &p, nil
}

// HasPassed reports whether the passed file at path names a pass. No file,
// or one that cannot be read, names none.
func HasPassed(path string) bool {
	p, err := ReadPassed(path)
	return err == nil && p != nil && p.FirstMS > 0
}

// WritePassed writes p to path as WriteCheckpoints writes its file: one
// JSON line under a temporary name beside it, synced and renamed over it at
// 0600 (store.ReplaceFile), with its directory created at 0700 where it is
// absent. The Stop writes it once, at the Stop where a run bound to the
// pending gate first passed (StopView.FirstPass). Two Stops that see their
// first passes at once both write, and the last writer's time stands, which
// moves the time and never whether a pass was seen.
func WritePassed(path string, p *Passed) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	if b = append(b, '\n'); len(b) > MaxPassedBytes {
		return fmt.Errorf("verify: passed %s would be over its %d-byte cap", path, MaxPassedBytes)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return store.ReplaceFile(path, b)
}
