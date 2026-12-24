package knowledge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fromOf is what the file of rows at path says it was imported from.
func fromOf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f.From
}

// TestM1_TwoSourcesOfOneBaseNameAreHeldApart: a row names its file by the
// base name, so held by the rows alone old/FAILURE-LEDGER.txt took the place
// of the rows notes/FAILURE-LEDGER.txt gave, with no word of it. The file of
// rows says the path from the root its source was read at, and a source at
// another path is refused, naming both, with the file left as it was. The
// same source imported again is not, however its path is spelled, and no
// row's own source changes: it is the base name still. Break: hold a file
// that says its source by its rows, and the second ledger replaces the first.
func TestM1_TwoSourcesOfOneBaseNameAreHeldApart(t *testing.T) {
	root := t.TempDir()
	first := put(t, filepath.Join(root, "notes", "FAILURE-LEDGER.txt"), ledgerText)
	second := put(t, filepath.Join(root, "old", "FAILURE-LEDGER.txt"), strings.Replace(ledgerText, "B227", "B900", 1))
	if _, err := Import(root, []string{first}, indexed(), rid, rev); err != nil {
		t.Fatal(err)
	}
	written := filepath.Join(root, Dir, "failure-ledger.json")
	was, err := os.ReadFile(written)
	if err != nil {
		t.Fatal(err)
	}
	if got := fromOf(t, written); got != "notes/FAILURE-LEDGER.txt" {
		t.Errorf("the file says it is from %q; want the source's path from the root, in slashes", got)
	}
	rows, err := ReadDir(root)
	if err != nil || len(rows) == 0 || rows[0].Source.File != "FAILURE-LEDGER.txt" {
		t.Fatalf("rows %d, %v, the first from %+v; want each row's file the base name still", len(rows), err, rows)
	}

	rep, err := Import(root, []string{second}, indexed(), rid, rev)
	if err == nil || len(rep.Sources) != 0 {
		t.Fatalf("a ledger of the same base name in another directory: report %+v, error %v; want refused", rep.Sources, err)
	}
	for _, want := range []string{"failure-ledger.json", "notes/FAILURE-LEDGER.txt", second} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	if now, err := os.ReadFile(written); err != nil || string(now) != string(was) {
		t.Errorf("failure-ledger.json changed under a refused import (%v)", err)
	}

	for name, spelled := range map[string]string{
		"as it was":       first,
		"with a dot":      filepath.Join(root, "notes", ".", "FAILURE-LEDGER.txt"),
		"by a way around": filepath.Join(root, "old", "..", "notes", "FAILURE-LEDGER.txt"),
	} {
		if _, err := Import(root, []string{spelled}, indexed(), rid, rev); err != nil {
			t.Errorf("the source that wrote the file, spelled %s: %v", name, err)
		}
		if now, err := os.ReadFile(written); err != nil || string(now) != string(was) {
			t.Errorf("spelled %s: the same source imported again changed its file (%v)", name, err)
		}
	}
}

// TestM1_ADirectoryOfRecordsIsHeldByItsPath: two directories of one base
// name are two sources too, and the file of a directory's rows says its
// path with a slash after it.
func TestM1_ADirectoryOfRecordsIsHeldByItsPath(t *testing.T) {
	root := t.TempDir()
	record := "# 7. Sidecars\n\n## Status\n\nAccepted\n\n## Decision\n\nFacts enter through sidecars.\n"
	docs, old := filepath.Join(root, "docs", "adr"), filepath.Join(root, "old", "adr")
	put(t, filepath.Join(docs, "0007-sidecars.md"), record)
	put(t, filepath.Join(old, "0007-sidecars.md"), record)
	if _, err := Import(root, []string{docs}, indexed(), rid, rev); err != nil {
		t.Fatal(err)
	}
	if got := fromOf(t, filepath.Join(root, Dir, "adr.json")); got != "docs/adr/" {
		t.Errorf("the file says it is from %q; want docs/adr/", got)
	}
	if _, err := Import(root, []string{old}, indexed(), rid, rev); err == nil || !strings.Contains(err.Error(), "docs/adr/") {
		t.Errorf("a directory of the same base name elsewhere: %v; want refused, naming docs/adr/", err)
	}
	if _, err := Import(root, []string{docs + string(filepath.Separator)}, indexed(), rid, rev); err != nil {
		t.Errorf("the directory that wrote the file, imported again: %v", err)
	}
}

// TestM1_AFileWrittenBeforeIsHeldByItsRows: a file of rows that says no
// source was written before one was kept, or by another writer. It is held
// as it was then, by what its rows name: a source of another base name is
// refused, one of the same replaces it, and the file then says its source.
func TestM1_AFileWrittenBeforeIsHeldByItsRows(t *testing.T) {
	root := t.TempDir()
	src := put(t, filepath.Join(root, "notes", "FAILURE-LEDGER.txt"), ledgerText)
	rows, _ := ParseLedger("FAILURE-LEDGER.txt", []byte(ledgerText))
	written, err := WriteFile(root, "failure-ledger", rows)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(written); err != nil || strings.Contains(string(b), `"from"`) {
		t.Fatalf("WriteFile, which is no import, says a source (%v)", err)
	}
	shadow := put(t, filepath.Join(root, "old", "failure_ledger.md"), notesText)
	if _, err := Import(root, []string{shadow}, indexed(), rid, rev); err == nil || !strings.Contains(err.Error(), "FAILURE-LEDGER.txt") {
		t.Errorf("a source of another base name over a file that says none: %v; want refused by its rows", err)
	}
	if _, err := Import(root, []string{src}, indexed(), rid, rev); err != nil {
		t.Fatalf("the source its rows name: %v", err)
	}
	if got := fromOf(t, written); got != "notes/FAILURE-LEDGER.txt" {
		t.Errorf("after the import the file says it is from %q; want notes/FAILURE-LEDGER.txt", got)
	}
}
