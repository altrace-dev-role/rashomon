package hook

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/index"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/pylite"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// outsideLineOf is the outside line for shown, the edited file's path as
// the line shows it (shownPath), and name, the printed name of the
// language whose reader placed the file in no unit (lang.Registry.Name),
// spelled out as kindLineOf is.
func outsideLineOf(shown, name string) string {
	return "rashomon: " + shown + " is outside every " + name +
		" project rashomon indexed; its callers and conflicts were not checked."
}

// outsideWords is the outside line's words after the path, which no other
// line holds.
const outsideWords = " is outside every "

// outsideFix is cg2PyFix, whose configuration declares the py unit inv
// alone, with a yes on file of 9 (the scope pylite states its files kept
// from, lang.KeptFrom, so a .py edit passes the gate: keptGoEdit) and a
// Python project nested at tools/sub, a pyproject.toml the configuration
// does not name, so the reader places its files in no unit of the index.
func outsideFix(t *testing.T) *ovFix {
	t.Helper()
	cg2Scope(t, 9, nil)
	f, _ := cg2PyFix(t)
	manifest := filepath.Join(f.repo, "tools", "sub", "pyproject.toml")
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifest, []byte("[project]\nname = \"sub\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return f
}

// TestOutsideLine_IsSaidOncePerSessionAndLanguage: under outsideFix, an
// edit of a .py file in the unit inv keeps its overlay group and says no
// outside line; an edit of a .py file of the nested project says the
// outside line as a system message alone, naming the file, and keeps no
// group; a second file of the project in the session says nothing, and a
// second session says the line again; the marker the session holds is the
// language's. Break: drop the outside case from takeKindLine (no line),
// key the marker by the file (the second file repeats), keep it
// store-wide (the second session is silent), or name the language by its
// code (the line reads py).
func TestOutsideLine_IsSaidOncePerSessionAndLanguage(t *testing.T) {
	f := outsideFix(t)
	if b := f.kindPost(ovSess, "toolu_in1", cg2PyRel); bytes.Contains(b, []byte(outsideWords)) {
		t.Errorf("the edit in the unit inv printed %q; want no outside line", b)
	}
	const nested, sibling = "tools/sub/pkg/x.py", "tools/sub/pkg/y.py"
	want := outsideLineOf(nested, pylite.Name)
	if got := kindSaid(t, f.kindPost(ovSess, "toolu_out1", nested)); got != want {
		t.Errorf("the first edit outside every unit said %q; want %q", got, want)
	}
	if b := f.kindPost(ovSess, "toolu_out2", sibling); b != nil {
		t.Errorf("a second file outside every unit in the session printed %q; want nothing", b)
	}
	if got := kindSaid(t, f.kindPost("sess-ov-2", "toolu_out3", nested)); got != want {
		t.Errorf("a second session said %q; want %q", got, want)
	}
	if !f.st.NoticeTaken(ovSess, store.OutsideNoticeName(pylite.Lang)) {
		t.Errorf("the session holds no outside marker for %s", pylite.Lang)
	}
	groups, _, _ := f.read()
	kept := map[graph.ID]int{}
	for _, g := range groups {
		kept[g.File]++
	}
	if kept[graph.FileID(cg2PyRel)] == 0 {
		t.Errorf("the edit in the unit inv kept no overlay group; the log holds %v", kept)
	}
	for _, rel := range []string{nested, sibling} {
		if n := kept[graph.FileID(rel)]; n != 0 {
			t.Errorf("the edit of %s outside every unit kept %d overlay groups; want none", rel, n)
		}
	}
}

// TestOutsideLine_AGoEditThatDoesNotParseSaysNothing: under outsideFix, an
// edit of a .go file to content that does not parse passes the gate and
// reads to no record, as the nested project's .py edits do; the Go reader
// places every file in a unit (gopg's Unit), so the gate holds no outside
// language and the post says no outside line. Break: set the outside
// language without the unit check (the line names pkg/c.go as outside
// every Go project).
func TestOutsideLine_AGoEditThatDoesNotParseSaysNothing(t *testing.T) {
	f := outsideFix(t)
	p := f.kindFlushed(ovSess, "toolu_go1", "pkg/c.go", "")
	if !p.gate.ok {
		t.Fatal("premise: the gate stopped the .go edit before its reader; want it passed (keptGoEdit)")
	}
	if p.gate.outside != "" {
		t.Errorf("the gate holds %q as the outside language; want none", p.gate.outside)
	}
	if b := p.Steer(stEnv(0)); bytes.Contains(b, []byte(outsideWords)) {
		t.Errorf("the .go edit printed %q; want no outside line", b)
	}
}

// TestOutsideLine_AnUnprintablePathIsQuoted: the line names the edited file
// as shownPath shows it, quoted as a Go string where the path holds a
// format rune such as the right-to-left override or a newline, so it
// cannot turn its line around or write a line of its own, and names the
// language by its printed name, or by its code where the registry states
// none; the marker taken is the language's. Break: print the path raw,
// key the marker by the file, or name the language by its code.
func TestOutsideLine_AnUnprintablePathIsQuoted(t *testing.T) {
	var empty lang.Registry
	for _, c := range []struct {
		rel, shown, code, name string
		reg                    *lang.Registry
	}{
		{"a/\u202e.py", `"a/\u202e.py"`, pylite.Lang, pylite.Name, index.Wire()},
		{"a/b\n.py", `"a/b\n.py"`, pylite.Lang, pylite.Name, index.Wire()},
		{"a/b.f", "a/b.f", "fake", "fake", &empty},
	} {
		st := mustOpen(t)
		if err := os.MkdirAll(st.RunDir("s1"), 0o700); err != nil {
			t.Fatal(err)
		}
		p := &Post{st: st, sessionID: "s1", event: "PostToolUse", gate: keptGate{rel: c.rel, reg: c.reg, outside: c.code}}
		line, marker := p.takeKindLine(steer.ArmLive)
		if want := outsideLineOf(c.shown, c.name); line != want {
			t.Errorf("for %q the line reads %q; want %q", c.rel, line, want)
		}
		if want := store.OutsideNoticeName(c.code); marker != want {
			t.Errorf("for %q the marker taken is %q; want the language's %q", c.rel, marker, want)
		}
	}
}
