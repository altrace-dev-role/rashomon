package engine

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// The Wave VIII audit's R0 shapes (W8-Audit-3, E1 to E3 and E5): each test
// is one prompt the name reader claimed a unit for that it must not, beside
// the twin that keeps its claim.

// wordNamed is the prompt's named word w, or the zero word and false.
func wordNamed(t *testing.T, g *graph.Store, prompt, w string) (Roles, NamedWord, bool) {
	t.Helper()
	r := roles(t, g, prompt)
	for _, nw := range r.Named.Words {
		if nw.Word == w {
			return r, nw, true
		}
	}
	return r, NamedWord{}, false
}

// "unit tests" names no unit called tests: "unit" tags the word before it,
// never the one after (E1). The word before "unit" is still a tag.
func TestNames_UnitTestsIsNoScopeTag(t *testing.T) {
	g := synth(t, []synFile{
		{"tests", "tests/helpers.py", []synSym{fn("make_fixture")}},
		{"src/app", "src/app/parser.py", []synSym{fn("parse")}},
	}, nil, nil)
	r := roles(t, g, "Add unit tests for the parser.")
	if r.Named.Unit != "" {
		t.Fatalf("named unit %q words %+v, want no named unit", r.Named.Unit, r.Named.Words)
	}
	for _, nw := range r.Named.Words {
		if nw.Kind == NamedTag {
			t.Errorf("word %+v read as a scope tag", nw)
		}
	}
	if _, nw, ok := wordNamed(t, g, "The fixtures of the tests unit leak a handle.", "tests"); !ok || nw.Kind != NamedTag || nw.Unit != "tests" {
		t.Errorf("word %+v found %v, want tests named by the tag word after it", nw, ok)
	}
}

// "package tests" and "module tests" are the tests of a package, not a unit
// called tests, though the repository has one (Wave IX C4). A word after
// "package" that is not "tests" is still its name, and so is tests itself in
// code font or before the tag word.
func TestNames_PackageTestsIsNoScopeTag(t *testing.T) {
	g := synth(t, []synFile{
		{"tests", "tests/helpers.py", []synSym{fn("make_fixture")}},
		{"src/auth", "src/auth/token.py", []synSym{fn("issue")}},
	}, nil, nil)
	for _, prompt := range []string{"Run the package tests.", "The module tests are slow.", "Fix the package test that hangs."} {
		if r := roles(t, g, prompt); r.Named.Unit != "" {
			t.Errorf("%q: named unit %q words %+v, want none", prompt, r.Named.Unit, r.Named.Words)
		}
	}
	for prompt, want := range map[string][2]string{
		"Refactor package auth to cache keys.":    {"auth", "src/auth"},
		"Move the fixtures of package `tests`.":   {"tests", "tests"},
		"The fixtures of the tests package leak.": {"tests", "tests"},
	} {
		if _, nw, ok := wordNamed(t, g, prompt, want[0]); !ok || nw.Kind != NamedTag || nw.Unit != want[1] {
			t.Errorf("%q: word %+v found %v, want %s named by its tag", prompt, nw, ok, want[1])
		}
	}
}

// A word of the engine's own lists beside a tag word is no name and
// discloses nothing ("the package"), unless a unit bears it ("the install
// package": install is a verb of the lists and a unit of the fixture) (E1).
func TestNames_AnEnglishWordIsATagOnlyWhenAUnitBearsIt(t *testing.T) {
	g := programFixture(t)
	r := roles(t, g, "Refactor the package so cmd is read once.")
	for _, nw := range r.Named.Words {
		if nw.Kind == NamedTag {
			t.Errorf("word %+v read as a scope tag, want none", nw)
		}
	}
	r, nw, ok := wordNamed(t, g, "The flaky check in the install package fails under load.", "install")
	if !ok || nw.Kind != NamedTag || nw.Unit != "install" || r.Named.Unit != "install" {
		t.Errorf("word %+v found %v named unit %q, want install by its tag", nw, ok, r.Named.Unit)
	}
}

// An owner several units declare names none of them and says so, as an
// identifier does (E2); one declarer keeps its unit.
func TestNames_AnOwnerDeclaredInTwoUnitsNamesNoUnit(t *testing.T) {
	g := synth(t, []synFile{
		{"internal/a", "internal/a/pool.py", []synSym{fn("DB"), fn("CLI")}},
		{"internal/b", "internal/b/conn.py", []synSym{fn("DB")}},
	}, nil, nil)
	r, nw, ok := wordNamed(t, g, "Fix the DB's retry loop.", "DB's")
	if !ok || nw.Unit != "" || nw.Node != "" || nw.Why != "2 units declare it" || nw.Refuses {
		t.Fatalf("word %+v found %v, want no unit and the two declarers disclosed", nw, ok)
	}
	if r.Named.Unit != "" {
		t.Errorf("named unit %q, want none", r.Named.Unit)
	}
	if _, nw, ok := wordNamed(t, g, "Fix the CLI's retry loop.", "CLI's"); !ok || nw.Unit != "internal/a" || nw.Node == "" {
		t.Errorf("word %+v found %v, want the one declarer internal/a", nw, ok)
	}
}

// A bare file name is its stem and its extension: config.yaml is not
// config.go (E3), and refuses the ladder as go.mod does. The same stem with
// the file's own extension names the file.
func TestNames_ABareFileNameMatchesItsExtension(t *testing.T) {
	g := synth(t, []synFile{
		{"internal/settings", "internal/settings/config.go", []synSym{fn("load")}},
		{"internal/store", "internal/store/store.go", []synSym{fn("open")}},
	}, nil, nil)
	r, nw, ok := wordNamed(t, g, "Add a retries key in config.yaml.", "config.yaml")
	if !ok || nw.Unit != "" || nw.Node != "" || !nw.Refuses {
		t.Fatalf("word %+v found %v, want a refused place the index lacks", nw, ok)
	}
	if r.Found() {
		t.Errorf("why %q path %q, want the ladder refused on config.yaml", r.Why, r.Path)
	}
	if _, nw, ok := wordNamed(t, g, "Add a retries key in config.go.", "config.go"); !ok || string(nw.Node) != "file:internal/settings/config.go" || nw.Unit != "internal/settings" {
		t.Errorf("word %+v found %v, want the file config.go", nw, ok)
	}
	if _, nw, ok := wordNamed(t, g, "config_test.go:12 fails on an empty key.", "config_test.go:12"); !ok || string(nw.Node) != "file:internal/settings/config.go" {
		t.Errorf("word %+v found %v, want the test file read as config.go", nw, ok)
	}
}

// A unit named as the stem is not the file either when the index holds no
// file of that extension (E3's segment fallback); an extension the index
// holds keeps the unit's reading.
func TestNames_ABareFileNameOfAnotherKindNamesNoUnitByItsStem(t *testing.T) {
	g := synth(t, []synFile{
		{"config", "config/load.go", []synSym{fn("load")}},
		{"store", "store/store.go", []synSym{fn("open")}},
	}, nil, nil)
	if _, nw, ok := wordNamed(t, g, "Add a retries key in config.yaml.", "config.yaml"); !ok || nw.Unit != "" || !nw.Refuses {
		t.Fatalf("word %+v found %v, want a refused place and no unit", nw, ok)
	}
	if _, nw, ok := wordNamed(t, g, "Add a retries key in config.go.", "config.go"); !ok || nw.Unit != "config" {
		t.Errorf("word %+v found %v, want the config unit by its name", nw, ok)
	}
}

// reuseHits leaves the corpus's name tokens as they were (E5): uniq
// compacts in place, and the fields are the corpus's own slices.
func TestReuseHits_LeavesTheFieldsNameAlone(t *testing.T) {
	f := Fields{Name: []string{"a", "a", "b"}}
	h := reuseHits(f, nil, nil, nil, nil, map[string]float64{"a": 1})
	if want := []string{"a", "a", "b"}; !slices.Equal(f.Name, want) {
		t.Errorf("name tokens %v after the read, want %v", f.Name, want)
	}
	if h.precision != 0.5 {
		t.Errorf("precision %v, want 0.5: one of the two distinct name tokens is asked", h.precision)
	}
}
