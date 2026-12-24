package knowledge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wroteNothing fails t where anything is under root's knowledge directory.
func wroteNothing(t *testing.T, root, what string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, Dir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s: a refused import wrote under %s (%v)", what, Dir, err)
	}
}

// TestRT63_M5_ASourceWithNoNameIsRefused: a source is written under its base
// name's letters and digits, and one that has none had the bare extension
// for its file, which ReadDir reads as rows. It is refused by its path, with
// nothing written, alone or after a source that has a name. Break: drop the
// check, and the first import writes .json.
func TestRT63_M5_ASourceWithNoNameIsRefused(t *testing.T) {
	root := t.TempDir()
	ledger := put(t, filepath.Join(root, "notes", "FAILURE-LEDGER.txt"), ledgerText)
	for _, base := range []string{"---.md", "__.txt", ".md"} {
		bare := put(t, filepath.Join(root, "notes", base), notesText)
		for _, srcs := range [][]string{{bare}, {ledger, bare}} {
			rep, err := Import(root, srcs, indexed(), rid, rev)
			if err == nil || len(rep.Sources) != 0 || !strings.Contains(err.Error(), bare) {
				t.Errorf("%s among %d sources: report %+v, error %v; want it refused by its path", base, len(srcs), rep.Sources, err)
			}
			wroteNothing(t, root, base)
		}
	}
}

// TestRT63_M5_EverySourceIsReadBeforeAnyIsWritten: an import that is refused
// for one source reports nothing, so it must have written nothing for the
// sources before it. Before, each source was written as it was read, and a
// source that did not read left the rows of the ones before it on disk
// behind an import that said it had failed. Break: write each source as it
// is read, and the ledger's rows are there.
func TestRT63_M5_EverySourceIsReadBeforeAnyIsWritten(t *testing.T) {
	root := t.TempDir()
	ledger := put(t, filepath.Join(root, "notes", "FAILURE-LEDGER.txt"), ledgerText)
	missing := filepath.Join(root, "notes", "MISSING.md")
	rep, err := Import(root, []string{ledger, missing}, indexed(), rid, rev)
	if !errors.Is(err, os.ErrNotExist) || len(rep.Sources) != 0 {
		t.Fatalf("report %+v, error %v; want the missing source's refusal and no report", rep.Sources, err)
	}
	wroteNothing(t, root, "a source that does not read")
}

// TestRT63_M5_AnotherSourcesRowsAreNotReplaced: two sources of one name are
// held apart within one import, and from one import to the next too: where
// name.json holds the rows of another source, the import is refused, naming
// the file, the source that wrote it and the one that would replace it, and
// the file is left as it was. The source that wrote it is imported again as
// before, a directory of records after a record is added to it, and a file
// that does not read as rows of this schema is replaced. Break: drop the
// check (kept), and the notes' rows take the place of the ledger's.
func TestRT63_M5_AnotherSourcesRowsAreNotReplaced(t *testing.T) {
	root := t.TempDir()
	ledger := put(t, filepath.Join(root, "notes", "FAILURE-LEDGER.txt"), ledgerText)
	shadow := put(t, filepath.Join(root, "old", "failure_ledger.md"), notesText)
	other := put(t, filepath.Join(root, "notes", "APPROACH-NOTES.md"), notesText)
	if _, err := Import(root, []string{ledger}, indexed(), rid, rev); err != nil {
		t.Fatal(err)
	}
	written := filepath.Join(root, Dir, "failure-ledger.json")
	was, err := os.ReadFile(written)
	if err != nil {
		t.Fatal(err)
	}
	for name, srcs := range map[string][]string{"alone": {shadow}, "after a source of its own name": {other, shadow}} {
		rep, err := Import(root, srcs, indexed(), rid, rev)
		if err == nil || len(rep.Sources) != 0 {
			t.Fatalf("%s: report %+v, error %v; want refused with no report", name, rep.Sources, err)
		}
		for _, want := range []string{"failure-ledger.json", "FAILURE-LEDGER.txt", shadow} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q does not name %s", name, err, want)
			}
		}
		if now, err := os.ReadFile(written); err != nil || string(now) != string(was) {
			t.Errorf("%s: failure-ledger.json changed under a refused import (%v)", name, err)
		}
		if _, err := os.Stat(filepath.Join(root, Dir, "approach-notes.json")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: a refused import wrote approach-notes.json (%v)", name, err)
		}
	}
	if _, err := Import(root, []string{ledger}, indexed(), rid, rev); err != nil {
		t.Errorf("the source that wrote the file, imported again: %v", err)
	}

	dir := filepath.Join(root, "docs", "adr")
	put(t, filepath.Join(dir, "0007-sidecars.md"), "# 7. Sidecars\n\n## Status\n\nAccepted\n\n## Decision\n\nFacts enter through sidecars.\n")
	if _, err := Import(root, []string{dir}, indexed(), rid, rev); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "0008-proposal.md"), "# 8. A proposal\n\n## Status\n\nProposed\n\n## Decision\n\nWe might do it.\n")
	if rep, err := Import(root, []string{dir}, indexed(), rid, rev); err != nil || rep.Sources[0].Rows != 2 {
		t.Errorf("a directory of records imported again with one more: %+v, %v; want its two rows", rep.Sources, err)
	}
	if _, err := Import(root, []string{put(t, filepath.Join(root, "old", "ADR.md"), notesText)}, indexed(), rid, rev); err == nil || !strings.Contains(err.Error(), "adr.json") {
		t.Errorf("a file under the name of the directory's rows: %v; want refused, naming adr.json", err)
	}

	stale := filepath.Join(root, Dir, "approach-notes.json")
	if err := os.WriteFile(stale, []byte(`{"schema":0,"rows":[{"id":"X","source":{"file":"elsewhere.md"}}]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Import(root, []string{other}, indexed(), rid, rev); err != nil {
		t.Errorf("a file of another schema is not replaced: %v", err)
	}
	if rows, err := ReadDir(root); err != nil || len(rows) == 0 {
		t.Errorf("after the imports: %d rows, %v; want every file read", len(rows), err)
	}
}
