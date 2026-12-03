package engine

import (
	"fmt"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
)

// twoLanguageFixture is a directory two units share: unit:go:tools holds
// tools/frob.go, which declares Frobnicate, and unit:py:tools holds
// tools/helper.py, which declares load_helper; unit:go:other alone holds
// other/widget.go.
func twoLanguageFixture(t *testing.T) *graph.Store {
	t.Helper()
	rev := graph.RevCommit(graphtest.Commit)
	prov := graph.Prov{Extractor: "synth", Version: "1"}
	s := graph.NewStore()
	add := func(lang, unit, file, sym string) {
		u, f, id := graph.UnitID(lang, unit), graph.FileID(file), graph.SymID(lang, unit, "func", sym)
		for _, n := range []graph.Node{{ID: u, Kind: "unit"}, {ID: f, Kind: "file"}, {ID: id, Kind: "sym", Attrs: map[string]string{"symkind": "func"}}} {
			n.Tier, n.Conf, n.Rev, n.Prov = graph.Algorithmic, 1, rev, prov
			s.AssertNode(n)
		}
		s.AssertEdge(graph.Edge{Src: u, Pred: graph.Contains, Dst: f, Tier: graph.Algorithmic, Conf: 1, Rev: rev, Prov: prov})
		s.AssertEdge(graph.Edge{Src: f, Pred: graph.Declares, Dst: id, Tier: graph.Algorithmic, Conf: 1, Rev: rev, Prov: prov})
	}
	add("go", "tools", "tools/frob.go", "Frobnicate")
	add("py", "tools", "tools/helper.py", "load_helper")
	add("go", "other", "other/widget.go", "Widget")
	return s
}

// A unit is read by its id, not its path alone: where two units share a
// directory, a request that names a symbol or a file settles on the unit
// of that symbol's or file's own language, and the unit line and the
// evidence name that unit.
func TestUnits_TwoLanguagesInOneDirectory_TheNamedThingsLanguageWins(t *testing.T) {
	g := twoLanguageFixture(t)
	for _, tc := range []struct{ prompt, unit, file string }{
		{"In the tools package, fix Frobnicate so it handles a nil config", "unit:go:tools", "file:tools/frob.go"},
		{"In the tools package, fix load_helper so it handles a nil config", "unit:py:tools", "file:tools/helper.py"},
		{"Fix the nil config check in tools/frob.go", "unit:go:tools", "file:tools/frob.go"},
		{"Fix the nil config check in tools/helper.py", "unit:py:tools", "file:tools/helper.py"},
	} {
		b := Build(g, graph.RevCommit(graphtest.Commit), tc.prompt, Options{IDF: true})
		t.Logf("\n%s\nbrief:\n%s", b.Explain(), b.Text())
		if b.Roles.Unit != graph.ID(tc.unit) || b.Roles.File != graph.ID(tc.file) {
			t.Errorf("%q: unit %q file %q, want %s and %s", tc.prompt, b.Roles.Unit, b.Roles.File, tc.unit, tc.file)
		}
		if i := slices.IndexFunc(b.Lines, func(l Line) bool { return l.Role == "unit" }); i < 0 || b.Lines[i].Key != graph.ID(tc.unit) {
			t.Errorf("%q: lines %+v, want the unit line keyed %s", tc.prompt, b.Lines, tc.unit)
		}
	}
}

// A request that names the shared directory by its words alone names
// neither unit: a word that names it is disclosed as an identifier several
// units declare is, and a claim on it by the ladder or by the unit's own
// name is refused as ambiguous, in one way on every run. A directory one
// unit holds still names it.
func TestUnits_TwoLanguagesInOneDirectory_ThePathAloneIsAmbiguous(t *testing.T) {
	g := twoLanguageFixture(t)
	for _, tc := range []struct{ prompt, word, refused string }{
		{"In the tools package, handle a nil config", "tools", ""},
		{"Fix the check in tools/", "tools/", "named 'tools/': 2 units have the path tools"},
		{"Fix the check in src/tools", "src/tools", "named 'src/tools': 2 units have the path tools"},
		{"Fix TestTools_Nil", "TestTools_Nil", "ambiguous: 2 units have the path tools"},
		{"Fix the tools so they handle a nil config", "", "ambiguous: 2 units have the path tools"},
		{"Fix the TOOLS's nil config check", "TOOLS's", ""},
		{"Fix tools/missing.go so it handles a nil config", "tools/missing.go", ""},
		{"Fix tools.go so it handles a nil config", "tools.go", ""},
		{"Fix tools.Missing so it handles a nil config", "tools.Missing", ""},
	} {
		first := ""
		for i := 0; i < 50; i++ {
			b := Build(g, graph.RevCommit(graphtest.Commit), tc.prompt, Options{IDF: true})
			got := fmt.Sprintf("%s %s %+v %+v\n%s", b.Roles.Unit, b.Roles.Why, b.Roles.Picks, b.Roles.Named, b.Text())
			if i > 0 {
				if got != first {
					t.Fatalf("%q: run %d differs:\n%s\nfirst:\n%s", tc.prompt, i, got, first)
				}
				continue
			}
			first = got
			t.Logf("\n%s\n%s", b.Explain(), got)
			r := b.Roles
			if r.Unit != "" || r.Named.Unit != "" {
				t.Errorf("%q: unit %q named %q, want none", tc.prompt, r.Unit, r.Named.Unit)
			}
			if w := slices.IndexFunc(r.Named.Words, func(w NamedWord) bool { return w.Word == tc.word }); tc.word != "" &&
				(w < 0 || r.Named.Words[w].Unit != "" || r.Named.Words[w].Why != "2 units have the path tools") {
				t.Errorf("%q: words %+v, want %q disclosed as the path of 2 units", tc.prompt, r.Named.Words, tc.word)
			}
			if tc.refused != "" && (len(r.Picks) == 0 || r.Picks[0].Refused != tc.refused) {
				t.Errorf("%q: picks %+v, want the claim refused: %s", tc.prompt, r.Picks, tc.refused)
			}
			if tc.word == "" && (len(r.Picks) < 2 || r.Picks[0].ID != "unit:go:tools" || r.Picks[1].ID != "unit:py:tools") {
				t.Errorf("%q: picks %+v, want the two tied units in the order of their ids", tc.prompt, r.Picks)
			}
		}
	}
	r := roles(t, g, "In the other package, fix Widget so it handles a nil config")
	if r.Unit != "unit:go:other" || r.Named.Unit != "other" {
		t.Errorf("unit %q named %q, want unit:go:other", r.Unit, r.Named.Unit)
	}
	r = roles(t, g, "In the other package, handle a nil config")
	if r.Unit != "unit:go:other" {
		t.Errorf("unit %q, want unit:go:other by its path alone", r.Unit)
	}
}

// A record the request names claims the unit its evidence lies in by the
// evidence's own language where two units share the directory.
func TestUnits_TwoLanguagesInOneDirectory_ARecordClaimsItsEvidencesUnit(t *testing.T) {
	for _, tc := range []struct{ file, unit string }{{"tools/frob.go", "unit:go:tools"}, {"tools/helper.py", "unit:py:tools"}} {
		g := twoLanguageFixture(t)
		record(t, g, "dec:D9", "decision", tc.file)
		r := roles(t, g, "Follow D9 when the config is nil")
		if r.Unit != graph.ID(tc.unit) {
			t.Errorf("D9 on %s: unit %q, want %s", tc.file, r.Unit, tc.unit)
		}
	}
}

// A claim left on a path of several units with nothing that says which is
// refused as ambiguous; one whose node says which, or on a path of one
// unit, stands.
func TestUnits_AClaimOnASharedPathWithNoUnitIsRefused(t *testing.T) {
	g := twoLanguageFixture(t)
	rev := graph.RevCommit(graphtest.Commit)
	c := scan(g, rev)
	for _, tc := range []struct {
		named   Named
		unit    graph.ID
		refused string
	}{
		{Named{Unit: "tools"}, "", "ambiguous: 2 units have the path tools"},
		{Named{Unit: "tools", Node: "file:tools/helper.py"}, "unit:py:tools", ""},
		{Named{Unit: "other"}, "unit:go:other", ""},
	} {
		r := FindRoles(g, c, nil, map[string]float64{}, Frame{}, tc.named, nil, func(graph.ID) bool { return false })
		if r.Unit != tc.unit || len(r.Picks) == 0 || r.Picks[0].Refused != tc.refused {
			t.Errorf("%+v: unit %q picks %+v, want %q refused %q", tc.named, r.Unit, r.Picks, tc.unit, tc.refused)
		}
	}
}
