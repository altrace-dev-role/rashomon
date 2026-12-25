package brief

import (
	"fmt"
	"os"
	"path/filepath"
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

// TestW11_ABareRootPastTheWalksCapIsNotListed (W11-A2-M3): the listing that
// asks whether a root is bare comes before the walk, in the hook that starts a
// session, and is held to the walk's own cap: a root of exactly MaxWalkEntries
// entries is a bare Python project, and one of one entry more is none. Break:
// list the root whole, however many entries it has.
func TestW11_ABareRootPastTheWalksCapIsNotListed(t *testing.T) {
	root := project(t, map[string]string{"app.py": ""})
	add := func(name string) {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for i := range MaxWalkEntries - 1 {
		add(fmt.Sprintf("d%04d.csv", i))
	}
	if ents, ok := listed(root); !ok || len(ents) != MaxWalkEntries {
		t.Errorf("a root of %d entries: %d listed, %t; want it whole", MaxWalkEntries, len(ents), ok)
	}
	if ts := bareTallies(index.Wire(), root); len(ts) != 1 {
		t.Errorf("a bare root of %d entries is taken by %d languages, want 1", MaxWalkEntries, len(ts))
	}
	add("one-more.csv")
	if ts := bareTallies(index.Wire(), root); len(ts) != 0 {
		t.Errorf("a root of %d entries is taken by %d languages, want none", MaxWalkEntries+1, len(ts))
	}
	if got := fact(t, Build(root, "", Pointer{}, nil, index.Wire()), KindPackages).Text; got != "not read (no manifest at the root in a language read here)" {
		t.Errorf("a root of %d entries: packages %q, want it not read", MaxWalkEntries+1, got)
	}
	if ents, ok := listed(t.TempDir()); !ok || len(ents) != 0 {
		t.Errorf("an empty folder: %d entries, %t; want none, listed", len(ents), ok)
	}
	if _, ok := listed(filepath.Join(root, "absent")); ok {
		t.Error("a folder that is not there was listed")
	}
}
