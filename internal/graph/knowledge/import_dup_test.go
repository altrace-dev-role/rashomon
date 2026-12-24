package knowledge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestImport_RefusesTwoSourcesUnderOneName (W6-2): every source is written
// as its base name, lower case and without its extension, so two sources of
// one import can name one file, and the second's rows would replace the
// first's while the report counts both. Such an import is refused before
// anything is written, naming both sources and the file; a source given
// twice is refused the same way; and sources under names of their own are
// imported as before. Break: drop the check, and the first import here
// writes failure-ledger.json with the notes' rows alone.
func TestImport_RefusesTwoSourcesUnderOneName(t *testing.T) {
	root := t.TempDir()
	ledger := put(t, filepath.Join(root, "notes", "FAILURE-LEDGER.txt"), ledgerText)
	shadow := put(t, filepath.Join(root, "old", "failure_ledger.md"), notesText)
	notes := put(t, filepath.Join(root, "old", "APPROACH-NOTES.md"), notesText)
	for name, srcs := range map[string][]string{
		"two sources, one name":       {ledger, shadow},
		"a third source between them": {ledger, notes, shadow},
		"one source twice":            {ledger, ledger},
	} {
		rep, err := Import(root, srcs, indexed(), rid, rev)
		if err == nil || len(rep.Sources) != 0 {
			t.Fatalf("%s: report %+v, error %v; want refused with no report", name, rep.Sources, err)
		}
		for _, want := range []string{srcs[0], srcs[len(srcs)-1], "failure-ledger.json"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q does not name %s", name, err, want)
			}
		}
		if _, err := os.Stat(filepath.Join(root, Dir)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s: a refused import wrote under %s (%v)", name, Dir, err)
		}
	}
	rep, err := Import(root, []string{ledger, notes}, indexed(), rid, rev)
	if err != nil || len(rep.Sources) != 2 {
		t.Fatalf("sources under names of their own: report %+v, error %v; want both imported", rep.Sources, err)
	}
	for _, name := range []string{"failure-ledger.json", "approach-notes.json"} {
		if _, err := os.Stat(filepath.Join(root, Dir, name)); err != nil {
			t.Errorf("%s was not written: %v", name, err)
		}
	}
}
