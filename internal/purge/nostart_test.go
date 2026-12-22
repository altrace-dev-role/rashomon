package purge

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestNoStart_PurgeTakesTheNoStartMarker: the marker that the line that a
// session's start was not seen has printed is one of rashomon's run files,
// listed before its run directory and gone after purge. Break: leave it out of
// the run files, and the plan names it foreign and purge leaves the run
// directory behind.
func TestNoStart_PurgeTakesTheNoStartMarker(t *testing.T) {
	root := storeAt(t)
	rel := "runs/s1/" + store.FileNoticeNoStart
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p, err := Build(root, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(p.Foreign, abs) {
		t.Errorf("the plan names %s as foreign", rel)
	}
	file, dir := slices.Index(p.Files, abs), slices.Index(p.Files, filepath.Dir(abs))
	if file < 0 || dir < 0 || file > dir {
		t.Errorf("the plan lists %s at %d and its run directory at %d, want the marker first", rel, file, dir)
	}
	p.Execute()
	for _, f := range []string{rel, "runs/s1"} {
		if _, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f))); err == nil {
			t.Errorf("purge left %s", f)
		}
	}
}
