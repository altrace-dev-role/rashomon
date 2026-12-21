package knowledge

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestIGNk_WriteFileWritesTheIgnoreFileBesideTheRows (screen 20, rulings
// 53 and 217 item 6): the rows' write into a repository with no .rashomon
// leaves .rashomon/.gitignore holding the three lines beside the rows, and
// through a .rashomon that is a relative link to a directory inside the
// root, the file goes where the link points, beside the rows written
// through it. Break: drop the EnsureIgnoreBeside call from WriteFile.
func TestIGNk_WriteFileWritesTheIgnoreFileBesideTheRows(t *testing.T) {
	for _, linked := range []bool{false, true} {
		name := "no .rashomon"
		if linked {
			name = ".rashomon a relative link inside the root"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			folder := filepath.Join(root, ".rashomon")
			if linked {
				folder = filepath.Join(root, "elsewhere")
				if err := os.Mkdir(folder, 0o755); err != nil {
					t.Fatal(err)
				}
				writeSafeLink(t, "elsewhere", filepath.Join(root, ".rashomon"))
			}
			if _, err := WriteFile(root, "x", nil); err != nil {
				t.Fatalf("WriteFile: %v", err)
			}
			p := filepath.Join(folder, ".gitignore")
			if fi, err := os.Lstat(p); err != nil || !fi.Mode().IsRegular() {
				t.Fatalf("%s: %v (err %v); want a regular file", p, fi, err)
			}
			if got, err := os.ReadFile(p); err != nil || string(got) != graph.IgnoreLines {
				t.Errorf("%s holds %q (err %v); want %q", p, got, err, graph.IgnoreLines)
			}
			if fi, err := os.Lstat(filepath.Join(folder, "knowledge", "x.json")); err != nil || !fi.Mode().IsRegular() {
				t.Errorf("the rows beside it: %v (err %v); want knowledge/x.json", fi, err)
			}
		})
	}
}
