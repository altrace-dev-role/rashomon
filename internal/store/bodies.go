package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

// Transcript copies (card 4.1, PRD PF-RC14): a byte copy of a session's
// transcript, taken at SessionEnd, kept under DirBodies, read by CLI commands
// only. Off by default and on per project by the FileBodies switch, which
// caps the copies' total. That cap is theirs alone: Evict's
// (RASHOMON_STORE_CAP_BYTES) measures runs/ and this one measures bodies/,
// so neither moves the other.
const (
	// DirBodies holds a directory per project: <project>/<session>.jsonl.
	DirBodies = "bodies"
	// FileBodies is the switch: the project keys that keep copies, and the cap.
	FileBodies = "bodies.json"
	// BodiesTempPrefix names a copy in flight, renamed over its session's file
	// when complete, or left by a process that died first.
	BodiesTempPrefix = ".body.tmp-"
	// DefaultBodiesMaxBytes is the cap of a switch that names none (PRD).
	DefaultBodiesMaxBytes int64 = 2 << 30
	// maxBodiesSettingBytes bounds the switch's read: a list of keys.
	maxBodiesSettingBytes = 1 << 20
)

// ErrBodyOverCap is CopyBody's refusal of a transcript larger than the whole
// cap: no eviction could make room, so none is done.
var ErrBodyOverCap = errors.New("bodies: the transcript is larger than the cap")

// BodiesSetting is the switch's content.
type BodiesSetting struct {
	MaxBytes int64    `json:"max_bytes"`
	Projects []string `json:"projects"`
}

// ReadBodies reads root's switch; ok is false, with no error, when there is
// none, which is copies off.
func ReadBodies(root string) (set BodiesSetting, ok bool, err error) {
	f, err := regfile.Open(filepath.Join(root, FileBodies)) // a named pipe at the switch is an error, not a wait
	if errors.Is(err, fs.ErrNotExist) {
		return BodiesSetting{}, false, nil
	}
	if err != nil {
		return BodiesSetting{}, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxBodiesSettingBytes+1))
	if err == nil && len(b) > maxBodiesSettingBytes {
		err = fmt.Errorf("%s is over %d bytes", FileBodies, maxBodiesSettingBytes)
	}
	if err == nil {
		err = json.Unmarshal(b, &set)
	}
	if err != nil {
		return BodiesSetting{}, false, fmt.Errorf("%s: %w", FileBodies, err)
	}
	if set.MaxBytes <= 0 {
		set.MaxBytes = DefaultBodiesMaxBytes
	}
	return set, true, nil
}

// WriteBodies replaces root's switch with set.
func WriteBodies(root string, set BodiesSetting) error {
	b, err := json.Marshal(set)
	if err != nil {
		return err
	}
	return ReplaceFile(filepath.Join(root, FileBodies), append(b, '\n'))
}

// CopyBody copies transcriptPath to DirBodies/projectDir/<session>.jsonl when
// the switch lists projectKey, first evicting the oldest copies of every
// project so the total stays within the cap; the copy's mtime is now, the
// order eviction reads. Off, or a project not listed, is (false, nil) before
// the transcript is looked at. The caller names projectDir, one plain path
// element: it comes from internal/baseline, which imports this package. A
// link at DirBodies or at the project's directory is refused before anything
// is evicted or written (unlinkedDir): a copy is the session's content, and
// goes nowhere but under the store.
func (s *Store) CopyBody(sessionID, transcriptPath, projectKey, projectDir string, now time.Time) (bool, error) {
	set, on, err := ReadBodies(s.root)
	if err != nil || !on || !slices.Contains(set.Projects, projectKey) {
		return false, err
	}
	if !isPlainSegment(projectDir) {
		return false, fmt.Errorf("bodies: project directory %q is not one path element", projectDir)
	}
	info, err := os.Stat(transcriptPath)
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("bodies: %s is not a regular file", transcriptPath)
	}
	if info.Size() > set.MaxBytes {
		return false, ErrBodyOverCap
	}
	dir := filepath.Join(s.root, DirBodies, projectDir)
	dst := filepath.Join(dir, s.DirName(sessionID)+".jsonl")
	if err := unlinkedDir(dir); err != nil {
		return false, err
	}
	if err := s.evictBodies(set.MaxBytes-info.Size(), dst); err != nil {
		return false, err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return false, err
	}
	if err := copyBody(transcriptPath, info.Size(), dir, dst); err != nil {
		return false, err
	}
	return true, os.Chtimes(dst, now, now)
}

// unlinkedDir refuses a path that is there and is not a directory by its own
// name: a link, even one to a directory, or a file. Lstat reads the name and
// follows nothing, so a link put at bodies/ or at a project's directory
// cannot carry a copy, an eviction or a forget out of the store. A path not
// there yet is no refusal. The refusal is a *fs.PathError wrapping
// regfile.ErrNotDir.
func unlinkedDir(path string) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && fi.IsDir() {
		return nil
	}
	if err == nil {
		err = &fs.PathError{Op: "bodies", Path: path, Err: regfile.ErrNotDir}
	}
	return err
}

// copyBody writes size bytes of src to a temporary file in dir, 0600 and
// synced, and renames it over dst. A transcript still growing copies as it
// stood at the size CopyBody checked against the cap. The open is
// regfile.Open's, so a named pipe swapped in for the transcript after
// CopyBody's Stat is refused and never waited on.
func copyBody(src string, size int64, dir, dst string) error {
	in, err := regfile.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(dir, BodiesTempPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // a no-op after the rename; cleanup before it
	err = tmp.Chmod(fileMode)
	if err == nil {
		_, err = io.Copy(tmp, io.LimitReader(in, size))
	}
	if err == nil {
		err = syncFull(tmp) // through syncAs, as ReplaceFile's is, so REC-34's recorder sees it
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

// evictBodies removes copies (listBodies), oldest mtime first and by path
// among equals, until the rest total at most budget bytes. except, the file
// about to be replaced, is neither counted nor removed.
func (s *Store) evictBodies(budget int64, except string) error {
	all, total, err := s.listBodies(except)
	if err != nil {
		return err
	}
	slices.SortFunc(all, oldestFirst)
	for _, b := range all {
		if total <= budget {
			break
		}
		if err := os.Remove(b.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		total -= b.size
	}
	return nil
}

// BodiesTotal counts every project's copies and their bytes, the figures the
// cap holds: the files eviction counts, and only those.
func (s *Store) BodiesTotal() (int, int64, error) {
	all, total, err := s.listBodies("")
	return len(all), total, err
}

// BodyCopies lists projectDir's transcript copies, oldest first: the
// backtest's read (card P6), a CLI reader's, as every reader of copies is.
func (s *Store) BodyCopies(projectDir string) ([]string, error) {
	if !isPlainSegment(projectDir) {
		return nil, fmt.Errorf("bodies: project directory %q is not one path element", projectDir)
	}
	all, _, err := s.listBodies("")
	slices.SortFunc(all, oldestFirst)
	var out []string
	for _, f := range all {
		if filepath.Dir(f.path) == filepath.Join(s.root, DirBodies, projectDir) {
			out = append(out, f.path)
		}
	}
	return out, err
}

// bodyFile is one copy as listBodies finds it.
type bodyFile struct {
	path string
	size int64
	mod  time.Time
}

// oldestFirst orders copies by mtime, oldest first, and by path among equals:
// the order eviction removes them in and BodyCopies lists them in.
func oldestFirst(a, b bodyFile) int {
	if c := a.mod.Compare(b.mod); c != 0 {
		return c
	}
	return strings.Compare(a.path, b.path)
}

// listBodies lists every project's copies but except, and their total. A
// copy is a regular file named *.jsonl: a temporary file is a copy in
// flight, or one a crash left, which is purge's to remove, and any other
// file is the user's, as purge's treeFile has it. A link at DirBodies is
// refused (unlinkedDir), and a project's directory that is a link is not a
// directory to the listing, so no file outside the store is counted, listed
// or, by eviction, removed.
func (s *Store) listBodies(except string) ([]bodyFile, int64, error) {
	var all []bodyFile
	var total int64
	if err := unlinkedDir(filepath.Join(s.root, DirBodies)); err != nil {
		return nil, 0, err
	}
	projects, err := os.ReadDir(filepath.Join(s.root, DirBodies))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	for _, p := range projects {
		if !p.IsDir() {
			continue
		}
		dir := filepath.Join(s.root, DirBodies, p.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil, 0, err
		}
		for _, e := range entries {
			info, err := e.Info()
			path := filepath.Join(dir, e.Name())
			if err != nil || !info.Mode().IsRegular() || path == except || !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			all = append(all, bodyFile{path, info.Size(), info.ModTime()})
			total += info.Size()
		}
	}
	return all, total, nil
}

// ForgetBodies removes projectDir's copies, and the directory when nothing
// else is in it, and says how many copies went. A link at DirBodies or at
// the project's directory is refused and nothing is removed (unlinkedDir):
// the files a link leads to are not copies this store made.
func (s *Store) ForgetBodies(projectDir string) (int, error) {
	if !isPlainSegment(projectDir) {
		return 0, fmt.Errorf("bodies: project directory %q is not one path element", projectDir)
	}
	dir := filepath.Join(s.root, DirBodies, projectDir)
	for _, d := range []string{filepath.Dir(dir), dir} {
		if err := unlinkedDir(d); err != nil {
			return 0, err
		}
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		temp := strings.HasPrefix(name, BodiesTempPrefix)
		if !e.Type().IsRegular() || !(temp || strings.HasSuffix(name, ".jsonl")) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return removed, err
		}
		if !temp {
			removed++
		}
	}
	_ = os.Remove(dir) // left when it holds anything not a copy
	return removed, nil
}
