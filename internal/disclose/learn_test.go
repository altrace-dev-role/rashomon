package disclose

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestTRU23_LearnPathsAreInTheInventory: no hook writes the lesson ledger, so
// TestTRU23_EveryWrittenPathIsInTheInventory never reaches it. Here a lesson
// is imported, approved and labelled, the temporary files a crash in each
// write leaves are put beside them, and every file under learn/ is
// described by Default().Files (card P6). The lock those writes took is one
// of them: it is there after the first save, empty, and has a row of its own.
func TestTRU23_LearnPathsAreInTheInventory(t *testing.T) {
	const project = "work_proj-0123456789ab"
	root := t.TempDir()
	l, err := learn.Open(root, project, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Import(strings.NewReader(`{"lessons":[{"id":"a","text":"b"}]}`), time.Now(), ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Approve("a", time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := l.AppendLabel(learn.Label{LessonID: "a", SessionID: "s", Label: steer.LabelConfirmed}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(learn.DirLearn, project)
	written := []string{filepath.Join(learn.DirLearn, learn.FileKey)}
	for _, name := range []string{learn.FileLessons, learn.FileLabels, learn.FileActive, learn.FileSum, learn.FileLock} {
		written = append(written, filepath.Join(dir, name))
	}
	crashed := []string{filepath.Join(learn.DirLearn, "."+learn.FileKey+".tmp-1")}
	for _, name := range []string{learn.FileLessons, learn.FileActive, learn.FileSum} {
		crashed = append(crashed, filepath.Join(dir, "."+name+".tmp-1"))
	}
	for _, rel := range crashed {
		if err := os.WriteFile(filepath.Join(root, rel), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range append(written, crashed...) {
		if _, err := os.Lstat(filepath.Join(root, rel)); err != nil {
			t.Errorf("%s was not written: %v", rel, err)
		}
	}
	n := 0
	err = filepath.WalkDir(filepath.Join(root, learn.DirLearn), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		n++
		rel, err := filepath.Rel(root, p)
		if err == nil && !matchesAFileRule(rel, inv.Files) {
			t.Errorf("learn wrote %q, which Default().Files does not cover", rel)
		}
		if info, ierr := d.Info(); ierr == nil && info.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v, want 0600", rel, info.Mode().Perm())
		}
		return err
	})
	if err != nil || n != len(written)+len(crashed) {
		t.Errorf("walked %d files (%v), want %d", n, err, len(written)+len(crashed))
	}
}

// TestLOCK1_TheInventorySaysWhatAnUnsignedRowComesTo: a label row a stopped
// command left after the last signed save is dropped and named, and
// quarantines nothing (learn's settle). The manifest's row says so beside
// the rule it is the exception to, and the lock's row says the file is
// empty and that purge removes it.
func TestLOCK1_TheInventorySaysWhatAnUnsignedRowComesTo(t *testing.T) {
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	var sum, lock *FileRule
	for i, f := range inv.Files {
		switch {
		case f.Base == learn.DirLearn && f.Pattern == "*/"+learn.FileSum:
			sum = &inv.Files[i]
		case f.Base == learn.DirLearn && f.Pattern == "*/"+learn.FileLock:
			lock = &inv.Files[i]
		}
	}
	if sum == nil || lock == nil {
		t.Fatalf("the inventory holds state.sum's row: %v, the lock's row: %v", sum != nil, lock != nil)
	}
	if !strings.Contains(sum.Purpose, "sends every lesson back to proposed") ||
		!strings.Contains(sum.Purpose, "label rows a stopped command left after the last signed save are dropped and named") {
		t.Errorf("state.sum's purpose %q does not say a row after the last signed save is dropped", sum.Purpose)
	}
	if lock.Holds != "nothing (zero bytes)" || lock.RemovedBy != "purge" || lock.Mode != "0600" || lock.Owner != "learn" {
		t.Errorf("the lock's row is %+v; want an empty 0600 file of learn's that purge removes", *lock)
	}
}
