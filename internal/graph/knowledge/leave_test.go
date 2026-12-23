package knowledge

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// TestLeaveUnchanged_IsThePredicateAndWhatItCovers: a row says to leave
// paths unchanged by its paths_untouched predicate and by nothing else, and
// what it leaves is the predicate's pattern, the files it applies to in
// this repository, and, apart from those, its units' directories.
func TestLeaveUnchanged_IsThePredicateAndWhatItCovers(t *testing.T) {
	const rid = "github.com/example/plan"
	g := func(r string, local graph.ID) string { return string(graph.GlobalID(r, local)) }
	row := Row{Schema: Schema, ID: "D1", Kind: KindDecision, Clause: "it stays as it is", Status: StatusApproved, Tier: TierDeclared,
		AppliesTo: []string{g(rid, graph.FileID("cmd/a.go")), g(rid, graph.UnitID("go", "internal/verify")), g(rid, graph.UnitID("go", ".")),
			g("github.com/example/other", graph.FileID("other.go")), g(rid, graph.SymID("go", "keep", "func", "K")), "file:not-global.go"},
		Predicates: []Predicate{{Kind: spec.PredicateSymbolPresent, Arg: "x"}, {Kind: spec.PredicatePathsUntouched, Arg: "keep/*.go"}, {Kind: spec.PredicatePathsUntouched}}}
	got, ok := LeaveUnchanged(row, rid)
	if !ok {
		t.Fatal("a row with a paths_untouched predicate does not say to leave paths unchanged")
	}
	if want := []string{"keep/*.go", "/cmd/a.go"}; !slices.Equal(got.Patterns, want) {
		t.Errorf("patterns %q, want %q", got.Patterns, want)
	}
	if want := []string{"/internal/verify", "*"}; !slices.Equal(got.Units, want) {
		t.Errorf("units %q, want %q", got.Units, want)
	}
	covers := func(ps []string, rel string) bool {
		return slices.ContainsFunc(ps, func(p string) bool { return spec.MatchPath(p, rel) })
	}
	for rel, want := range map[string]bool{"keep/p.go": true, "cmd/a.go": true, "x/cmd/a.go": false, "other.go": false, "keep/sub/p.go": false, "not-global.go": false} {
		if covers(got.Patterns, rel) != want {
			t.Errorf("a pattern covers %s: %v, want %v", rel, !want, want)
		}
	}
	if !covers(got.Units[:1], "internal/verify/claims.go") || covers(got.Units[:1], "internal/verifyx/a.go") || !covers(got.Units[1:], "main.go") {
		t.Errorf("the units' directories %q do not cover what is under them and no more", got.Units)
	}

	for name, r := range map[string]Row{
		"another predicate":         {ID: "D2", Kind: KindDecision, Status: StatusApproved, Tier: TierDeclared, Predicates: []Predicate{{Kind: spec.PredicateSymbolPresent, Arg: "x"}}},
		"prose and no predicate":    {ID: "D3", Kind: KindDecision, Status: StatusApproved, Tier: TierDeclared, Title: "leave keep unchanged", Clause: "Keep keep/ untouched.", Text: "paths_untouched"},
		"no predicate and a target": {ID: "D4", Kind: KindDecision, AppliesTo: []string{g(rid, graph.FileID("cmd/a.go"))}},
	} {
		if l, ok := LeaveUnchanged(r, rid); ok || len(l.Patterns)+len(l.Units) != 0 {
			t.Errorf("%s: says to leave %+v unchanged", name, l)
		}
	}
	// What a row says is not whether a check compiles from it: a candidate
	// lesson with the predicate still says so.
	if l, ok := LeaveUnchanged(Row{ID: "L1", Kind: KindLesson, Status: StatusCandidate, Tier: TierInferred,
		Predicates: []Predicate{{Kind: spec.PredicatePathsUntouched, Arg: "docs"}}}, rid); !ok || !slices.Equal(l.Patterns, []string{"docs"}) {
		t.Errorf("a candidate lesson with the predicate: %+v %v", l, ok)
	}
}
