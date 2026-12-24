//go:build unix

package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRT63_M4_ARecordThatIsALinkIsRefused: a directory of records is one a
// clone fills, and a record in it that is a link was followed: the words of
// the file it led to, any file its reader may open, became a row a brief
// carries. A link is refused now, by its path and with the whole directory,
// whether it leads out of the directory or to a record beside it, and
// nothing is written; the same directory without the link is imported as
// before. Break: read each record by its path again, and the row of the
// first directory holds the words of the file outside it.
func TestRT63_M4_ARecordThatIsALinkIsRefused(t *testing.T) {
	const record = "# 7. Sidecars\n\n## Status\n\nAccepted\n\n## Decision\n\nFacts enter through sidecars.\n"
	outside := put(t, filepath.Join(t.TempDir(), "private.md"), "# 9. Private\n\n## Decision\n\nWORDS-OF-ANOTHER-TREE stay there.\n")
	for name, to := range map[string]string{"out of the directory": outside, "to a record beside it": "0007-sidecars.md"} {
		root := t.TempDir()
		dir := filepath.Join(root, "docs", "adr")
		put(t, filepath.Join(dir, "0007-sidecars.md"), record)
		link := filepath.Join(dir, "0009-private.md")
		if err := os.Symlink(to, link); err != nil {
			t.Fatal(err)
		}
		if rows, _, err := ParseADR(dir); err == nil || len(rows) != 0 || !strings.Contains(err.Error(), link) {
			t.Errorf("a link %s: ParseADR = %d rows, %v; want it refused by its path", name, len(rows), err)
		}
		rep, err := Import(root, []string{dir}, indexed(), rid, rev)
		if err == nil || len(rep.Sources) != 0 {
			t.Errorf("a link %s: report %+v, error %v; want refused with no report", name, rep.Sources, err)
		}
		wroteNothing(t, root, "a link "+name)

		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
		if rows, _, err := ParseADR(dir); err != nil || len(rows) != 1 || rows[0].ID != "ADR-0007" || rows[0].Source.File != "adr/0007-sidecars.md" {
			t.Errorf("the directory without the link: %+v, %v; want its one record", rows, err)
		}
	}
}

// TestRT63_M4_ARecordThatIsANamedPipeReturnsAtOnce: a record that is a
// named pipe with no writer does not hold the import, read through the root
// as it did not read by its path.
func TestRT63_M4_ARecordThatIsANamedPipeReturnsAtOnce(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "adr")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	readSafeReturnsInside(t, filepath.Join(dir, "0001-pipe.md"), func(string) {
		if rows, _, err := ParseADR(dir); err == nil {
			t.Errorf("a record that is a named pipe: %d rows and no error; want it refused", len(rows))
		}
	})
}
