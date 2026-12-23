package brief

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/index"
)

// TestBRIEFBARE_ABareRootCountsItsPythonDirectories: a root that holds no
// build manifest of any language is one Python project to the index (row
// 4), and the packages line counts the directories holding its .py files: a
// Makefile alone is no such manifest, and a virtual environment's folder is
// neither counted nor entered. A bare root with no .py file keeps the
// not-read line, as does a root holding a manifest of a language the brief
// does not count (BRIEF-BARE).
func TestBRIEFBARE_ABareRootCountsItsPythonDirectories(t *testing.T) {
	const notRead = "not read (no manifest at the root in a language read here)"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"two directories", map[string]string{"app.py": "", "pkg/mod.py": "", "docs/x.txt": ""}, "2 Python directories (walk)"},
		{"a Makefile alone", map[string]string{"Makefile": "all:\n", "app.py": ""}, "1 Python directory (walk)"},
		{"a virtual environment", map[string]string{"app.py": "", "venv/pyvenv.cfg": "", "venv/lib/site.py": ""}, "1 Python directory (walk)"},
		{"no .py file", map[string]string{"notes.txt": "", "lib/x.rs": "fn x() {}\n"}, notRead},
		{"package.json at the root", map[string]string{"package.json": "{}\n", "app.py": ""}, "0 TypeScript/JavaScript directories (walk)"},
	} {
		b := Build(project(t, c.files), "", Pointer{}, nil, index.Wire())
		if got := fact(t, b, KindPackages).Text; got != c.want {
			t.Errorf("%s: packages %q, want %q", c.name, got, c.want)
		}
	}
}
