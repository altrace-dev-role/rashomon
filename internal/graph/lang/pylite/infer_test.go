package pylite

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// unitRow is an inferred unit as a configuration declares it.
type unitRow struct {
	path, modRoot, modules, from string
}

func rows(us []lang.Unit) []unitRow {
	var out []unitRow
	for _, u := range us {
		out = append(out, unitRow{u.Path, u.ModRoot, strings.Join(u.Modules, ","), u.From})
	}
	return out
}

func leftPaths(ls []lang.Left) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Path)
		if l.Why == "" {
			out = append(out, "(no reason)")
		}
	}
	return out
}

// leftLines is each left-out path and its reason, as graph index prints it.
func leftLines(ls []lang.Left) []string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Path+": "+l.Why)
	}
	return out
}

// TestSETUP1_PY1_ASrcLayoutPackageIsAUnitAndNestedProjectsAreLeftOut: in
// click's layout the one package under src is a unit (mod_root src,
// modules [click]); docs and tests, which hold .py files outside src, are
// units whose modules start at the project's directory (a12ac4b2); and
// each project under examples is a project of its own (d3895a01), its
// module file or its package its unit. Nothing is left out. The name is
// kept from before d3895a01, when a nested project was left out.
func TestSETUP1_PY1_ASrcLayoutPackageIsAUnitAndNestedProjectsAreLeftOut(t *testing.T) {
	files := []string{
		"docs/conf.py",
		"examples/aliases/aliases.py",
		"examples/aliases/pyproject.toml",
		"examples/complex/complex/__init__.py",
		"examples/complex/pyproject.toml",
		"pyproject.toml",
		"src/click/__init__.py",
		"src/click/core.py",
		"src/click/py.typed",
		"tests/conftest.py",
		"tests/test_utils/__init__.py",
	}
	got := Resolver{}.Infer(files)
	want := []unitRow{
		{"docs", ".", "docs", "pyproject.toml"},
		{"examples/aliases/aliases.py", "examples/aliases", "aliases", "examples/aliases/pyproject.toml"},
		{"examples/complex/complex", "examples/complex", "complex", "examples/complex/pyproject.toml"},
		{"src/click", "src", "click", "pyproject.toml"},
		{"tests", ".", "tests", "pyproject.toml"},
	}
	if !slices.Equal(rows(got.Units), want) {
		t.Errorf("units %+v; want %+v", rows(got.Units), want)
	}
	if len(got.Left) != 0 {
		t.Errorf("left out %v; want nothing", leftPaths(got.Left))
	}
}

// TestSETUP1_PY2_AFlatLayoutPackageIsAUnit: with no src package the modules
// start at the project's directory, "." at the root; each package there is
// a unit, the manifest is not a module, and a project in a directory of its
// own beside it is a project too.
func TestSETUP1_PY2_AFlatLayoutPackageIsAUnit(t *testing.T) {
	files := []string{
		"other/__init__.py",
		"pkg/__init__.py",
		"pkg/a.py",
		"setup.cfg",
		"setup.py",
		"src/notes.txt",
	}
	got := Resolver{}.Infer(files)
	want := []unitRow{{"other", ".", "other", "setup.cfg"}, {"pkg", ".", "pkg", "setup.cfg"}}
	if !slices.Equal(rows(got.Units), want) {
		t.Errorf("units %+v; want %+v", rows(got.Units), want)
	}
	if len(got.Left) != 0 {
		t.Errorf("left out %v; want nothing", leftPaths(got.Left))
	}
}

// TestSETUP1_PY3_AModuleFileAndANamespacePackageAreNamed: at the modules'
// root a top-level module file and a directory of .py files with no
// __init__.py are each a unit of their own beside the package (a12ac4b2),
// named by the module an import names; a directory of no .py file is none;
// two sibling projects each take their own src. Nothing is left out.
func TestSETUP1_PY3_AModuleFileAndANamespacePackageAreNamed(t *testing.T) {
	files := []string{
		"app/pyproject.toml",
		"app/src/data/x.txt",
		"app/src/nspkg/a.py",
		"app/src/pkg/__init__.py",
		"app/src/tool.py",
		"svc/pyproject.toml",
		"svc/src/svc/__init__.py",
	}
	got := Resolver{}.Infer(files)
	want := []unitRow{
		{"app/src/nspkg", "app/src", "nspkg", "app/pyproject.toml"},
		{"app/src/pkg", "app/src", "pkg", "app/pyproject.toml"},
		{"app/src/tool.py", "app/src", "tool", "app/pyproject.toml"},
		{"svc/src/svc", "svc/src", "svc", "svc/pyproject.toml"},
	}
	if !slices.Equal(rows(got.Units), want) {
		t.Errorf("units %+v; want %+v", rows(got.Units), want)
	}
	if len(got.Left) != 0 {
		t.Errorf("left out %v; want nothing", leftPaths(got.Left))
	}
}

// TestSETUP1_PY4_InASrcLayoutWhatLiesOutsideSrcIsNamed: when a project's
// modules start at its src directory, each directory at the project's
// directory holding .py files, at any depth, and each .py file there but
// the setup.py manifest, is a unit whose modules start at the project's
// directory (a12ac4b2); a directory of no .py file, one of .pyi stubs alone
// among them, is none; and a project inside this one is a project of its
// own (d3895a01), its module file its unit. Nothing is left out.
func TestSETUP1_PY4_InASrcLayoutWhatLiesOutsideSrcIsNamed(t *testing.T) {
	files := []string{
		"docs/index.rst",
		"examples/demo/demo.py",
		"examples/demo/pyproject.toml",
		"noxfile.py",
		"pyproject.toml",
		"scripts/tool/run.py",
		"setup.py",
		"src/pkg/__init__.py",
		"stubs/pkg.pyi",
		"tests/test_a.py",
		"tests/unit/test_b.py",
	}
	got := Resolver{}.Infer(files)
	want := []unitRow{
		{"examples/demo/demo.py", "examples/demo", "demo", "examples/demo/pyproject.toml"},
		{"noxfile.py", ".", "noxfile", "pyproject.toml"},
		{"scripts", ".", "scripts", "pyproject.toml"},
		{"src/pkg", "src", "pkg", "pyproject.toml"},
		{"tests", ".", "tests", "pyproject.toml"},
	}
	if !slices.Equal(rows(got.Units), want) {
		t.Errorf("units %+v; want %+v", rows(got.Units), want)
	}
	if l := leftLines(got.Left); len(l) != 0 {
		t.Errorf("left out:\n%s\nwant nothing", strings.Join(l, "\n"))
	}
}

// TestSETUP1_PY5_EachReasonIsAKindThenWhatWasChecked: the reason for every
// path left out begins with one of package lang's kinds, which name no
// language, and then, in parentheses where it adds something, what the rule
// checked in Python's terms; a directory a default pytest run skips is the
// one path named in pytest's own words (leftPytestSkip). Since a12ac4b2 a
// module file, a directory of .py files with no __init__.py and source
// outside src are units, and since d3895a01 a nested project is one of its
// own, so what is left out here is a module name another unit owns
// (app/pkg.py, whose module pkg app/src/pkg owns) and a directory pytest
// skips (app/build).
func TestSETUP1_PY5_EachReasonIsAKindThenWhatWasChecked(t *testing.T) {
	files := []string{
		"app/build/gen.py",
		"app/conftest.py",
		"app/pkg.py",
		"app/pyproject.toml",
		"app/src/nsp/b.py",
		"app/src/pkg/__init__.py",
		"app/src/run.py",
		"app/tests/test_x.py",
		"flat/inner/pyproject.toml",
		"flat/nspkg/sub/a.py",
		"flat/pkg/__init__.py",
		"flat/pyproject.toml",
		"flat/tool.py",
	}
	got := Resolver{}.Infer(files)
	want := []unitRow{
		{"app/conftest.py", "app", "conftest", "app/pyproject.toml"},
		{"app/src/nsp", "app/src", "nsp", "app/pyproject.toml"},
		{"app/src/pkg", "app/src", "pkg", "app/pyproject.toml"},
		{"app/src/run.py", "app/src", "run", "app/pyproject.toml"},
		{"app/tests", "app", "tests", "app/pyproject.toml"},
		{"flat/nspkg", "flat", "nspkg", "flat/pyproject.toml"},
		{"flat/pkg", "flat", "pkg", "flat/pyproject.toml"},
		{"flat/tool.py", "flat", "tool", "flat/pyproject.toml"},
	}
	if !slices.Equal(rows(got.Units), want) {
		t.Errorf("units %+v; want %+v", rows(got.Units), want)
	}
	wantLeft := []string{
		"app/build: a directory pytest skips by default (build, dist, venv or a name ending .egg)",
		"app/pkg.py: a module name another unit already owns (pkg, owned by app/src/pkg)",
	}
	if l := leftLines(got.Left); !slices.Equal(l, wantLeft) {
		t.Errorf("left out:\n%s\nwant:\n%s", strings.Join(l, "\n"), strings.Join(wantLeft, "\n"))
	}
	kinds := []string{lang.LeftNameTaken, lang.LeftNoProject, lang.LeftEnvironment}
	words := append([]string{".py", "__init__", "python"}, Resolver{}.Manifests()...)
	checked := 0
	for _, l := range got.Left {
		if l.Why == leftPytestSkip {
			continue
		}
		checked++
		kind, _, _ := strings.Cut(l.Why, " (")
		if !slices.Contains(kinds, kind) {
			t.Errorf("%s: reason %q begins with none of package lang's kinds", l.Path, l.Why)
		}
		for _, w := range words {
			if strings.Contains(strings.ToLower(kind), w) || slices.Contains(strings.Fields(kind), "py") {
				t.Errorf("%s: the kind %q names Python (%q); the language's words go in the parentheses", l.Path, kind, w)
				break
			}
		}
	}
	if checked == 0 {
		t.Error("no reason was checked against package lang's kinds; want at least one path left out by one")
	}
}
