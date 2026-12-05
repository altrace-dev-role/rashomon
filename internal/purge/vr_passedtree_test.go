package purge

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// vrPassedStore lays out a store root as storeAt does and puts into it what the
// Stop leaves where a run bound to a project's test command first passes (card
// PYGATE1): the first-pass file, written by the product's own writer at the
// product's own path, and beside it the temporary name store.ReplaceFile
// writes it under before its rename, which a process that died in between
// leaves behind. The arrangement fails closed: a file the product reader does
// not read as a first pass is not the file this row is about.
func vrPassedStore(t *testing.T) (root, file, temp string) {
	t.Helper()
	root = storeAt(t)
	file = verify.PassedPath(root, "/work/repo")
	if err := verify.WritePassed(file, &verify.Passed{FirstMS: 1_700_000_000_000}); err != nil {
		t.Fatalf("arrangement: WritePassed(%s): %v", file, err)
	}
	if !verify.HasPassed(file) {
		t.Fatalf("arrangement: the product reader does not read %s as a first pass", file)
	}
	temp = filepath.Join(filepath.Dir(file), "."+filepath.Base(file)+".tmp-123")
	writeFiles(t, temp)
	return root, file, temp
}

// vrGone fails when path is still there.
func vrGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("%s is still there after the purge: %v", path, err)
	}
}

// TestVR_T68_PurgeTakesTheFirstPassFile (pm ruling 87, the manager's item 6):
// the first-pass file of a project and its temporary twin are rashomon's. A
// store holding one has them in the purge plan, with verify/passed and verify
// after them, and rashomon purge removes them; a file of the user's beside
// them is foreign and is left. TestTRU28 and TestTRU28b name the project
// index and the checkpoint files only; no test of this package names
// verify.PassedDir. Break: leave PassedDir out of ownTreeDir (purge.go:319).
func TestVR_T68_PurgeTakesTheFirstPassFile(t *testing.T) {
	t.Run("plan-lists-the-file-its-twin-and-the-directories-that-hold-them", func(t *testing.T) {
		root, file, temp := vrPassedStore(t)
		p, err := Build(root, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("plan files %q", p.Files)
		passed := filepath.Dir(file)
		for _, want := range []string{file, temp, passed, filepath.Dir(passed)} {
			if !slices.Contains(p.Files, want) {
				t.Errorf("the plan does not list %s", want)
			}
		}
		i, j, k := slices.Index(p.Files, file), slices.Index(p.Files, passed), slices.Index(p.Files, filepath.Dir(passed))
		if i >= 0 && j >= 0 && i > j {
			t.Errorf("%s is planned before %s, which holds it", passed, file)
		}
		if j >= 0 && k >= 0 && j > k {
			t.Errorf("%s is planned before %s, which holds it", filepath.Dir(passed), passed)
		}
	})

	t.Run("plan-leaves-a-file-of-the-users-in-the-passed-directory", func(t *testing.T) {
		root, file, temp := vrPassedStore(t)
		passed := filepath.Dir(file)
		mine := filepath.Join(passed, "mine.txt")
		writeFiles(t, mine)
		p, err := Build(root, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("plan files %q foreign %q", p.Files, p.Foreign)
		for _, want := range []string{file, temp} {
			if !slices.Contains(p.Files, want) {
				t.Errorf("the plan does not list %s", want)
			}
		}
		if !slices.Contains(p.Foreign, mine) || slices.Contains(p.Files, mine) {
			t.Errorf("%s is not foreign", mine)
		}
		if slices.Contains(p.Files, passed) {
			t.Errorf("the plan lists %s, which holds a file of the user's", passed)
		}
	})

	t.Run("apply-removes-the-file-its-twin-and-their-directories", func(t *testing.T) {
		root, file, temp := vrPassedStore(t)
		p, err := Build(root, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		out := p.Execute()
		t.Logf("removed %q remaining %q stranded %q", out.Removed, out.Remaining, out.Stranded)
		passed := filepath.Dir(file)
		for _, gone := range []string{file, temp, passed, filepath.Dir(passed)} {
			vrGone(t, gone)
		}
	})
}
