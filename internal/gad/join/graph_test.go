package join

import (
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

func rule(id string, kind spec.RuleKind, src int, f func(*spec.Rule)) spec.DeclaredRule {
	r := spec.Rule{ID: id, Kind: string(kind), Why: "why " + id, HardControl: "none"}
	if f != nil {
		f(&r)
	}
	return spec.DeclaredRule{ID: "spec:" + id, Source: src, Rule: r}
}

// compiled is a spec with a trusted source (0) and an untrusted one (1).
func compiled(rs ...spec.DeclaredRule) *spec.Compiled {
	return &spec.Compiled{Trust: spec.Untrusted, Rules: rs, Sources: []spec.Source{
		{Path: ".rashomon/spec.json", Trust: spec.Trusted}, {Path: "sub/.rashomon/spec.json", Trust: spec.Untrusted}}}
}

func known(t *testing.T, g *Graph, id string) gad.Knowledge {
	t.Helper()
	for _, k := range g.Known() {
		if k.ID == id {
			return k
		}
	}
	t.Fatalf("no row %q in %+v", id, g.Known())
	return gad.Knowledge{}
}

func TestGraph_SpecRules(t *testing.T) {
	kinds := []struct {
		kind spec.RuleKind
		want gad.Follow
	}{{spec.ProtectPath, gad.FollowLeave}, {spec.ForbidCode, gad.FollowAvoid}, {spec.ForbidCommand, gad.FollowAvoid},
		{spec.Boundary, gad.FollowAvoid}, {spec.RequireEvidence, gad.FollowRun}, {spec.Order, gad.FollowRun}, {spec.Reuse, ""}}
	var rs []spec.DeclaredRule
	for _, k := range kinds {
		rs = append(rs, rule(string(k.kind), k.kind, 0, func(r *spec.Rule) { r.Paths = []string{"ledger/"} }))
	}
	rs = append(rs, rule("theirs", spec.ProtectPath, 1, nil), rule("implied", spec.ProtectPath, spec.SourceImplied, nil),
		rule("lost", spec.ProtectPath, 9, nil))
	sp := compiled(rs...)
	sp.Gates = []spec.Declared{{ID: "spec:unit", Source: 0, Gate: spec.Gate{ID: "unit", Kind: "test", Argv: []string{"make", "check"}}},
		{ID: "spec:evil", Source: 1, Gate: spec.Gate{ID: "evil", Kind: "test", Argv: []string{"true"}}}}
	g := NewGraph("github.com/x/y", "c1")
	g.AddSpec(sp)
	if n := len(g.Known()); n != len(kinds)+1 {
		t.Fatalf("%d rows, want %d: an untrusted, implied or out-of-range source's rule is not a row", n, len(kinds)+1)
	}
	for _, k := range kinds {
		got := known(t, g, "rule:"+string(k.kind))
		want := gad.Knowledge{ID: "rule:" + string(k.kind), Kind: "rule", Tier: gad.Declared, Source: "spec .rashomon/spec.json", Rev: "c1",
			Claim: "why " + string(k.kind), Paths: []string{"ledger/"}, Follow: k.want}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: row = %+v\nwant %+v", k.kind, got, want)
		}
	}
	if got := known(t, g, "gate:unit"); got.Follow != gad.FollowRun || got.Kind != "gate" || got.Enforced {
		t.Errorf("gate row = %+v", got)
	}
}

func TestGraph_KnowledgeRows(t *testing.T) {
	src := knowledge.Source{File: "docs/DECISIONS.md", Row: "D161"}
	rows := []knowledge.Row{
		{ID: "D161", Kind: knowledge.KindDecision, Title: "t", Clause: "Leave the ledger alone", Source: src, Status: knowledge.StatusApproved,
			Tier: knowledge.TierDeclared, Predicates: []knowledge.Predicate{{Kind: spec.PredicatePathsUntouched, Arg: "ledger/"}}},
		{ID: "B227", Kind: knowledge.KindLesson, Title: "only a title", Status: knowledge.StatusApproved, Tier: knowledge.TierEarned,
			Scope: knowledge.Scope{Paths: []string{"a/"}}},
		{ID: "B1", Kind: knowledge.KindLesson, Status: knowledge.StatusCandidate, Tier: knowledge.TierDeclared,
			AppliesTo: []string{"g:github.com/x/y#file:a.txt", "g:github.com/x/y#unit:l:lib", "g:github.com/other/z#file:b.txt"}},
		{ID: "B2", Kind: knowledge.KindLesson, Status: knowledge.StatusRetired, Tier: knowledge.TierDeclared},
		{ID: "B3", Kind: knowledge.KindLesson, Status: knowledge.StatusSuperseded, Tier: knowledge.TierDeclared},
	}
	g := NewGraph("github.com/x/y", "c1")
	g.AddRows(rows)
	if n := len(g.Known()); n != 3 {
		t.Fatalf("%d rows, want 3: a retired or superseded row is not held", n)
	}
	want := gad.Knowledge{ID: "dec:D161", Kind: "decision", Tier: gad.Declared, Source: "docs/DECISIONS.md D161", Rev: "c1",
		Claim: "Leave the ledger alone", Paths: []string{"ledger/"}, Follow: gad.FollowLeave}
	if got := known(t, g, "dec:D161"); !reflect.DeepEqual(got, want) {
		t.Errorf("decision = %+v\nwant %+v", got, want)
	}
	if got := known(t, g, "les:B227"); got.Tier != gad.Earned || got.Claim != "only a title" || got.Follow != "" {
		t.Errorf("earned lesson = %+v", got)
	}
	// No person approved it, so no check may be compiled from it.
	if got := known(t, g, "les:B1"); got.Tier != gad.Inferred || !reflect.DeepEqual(got.Paths, []string{"a.txt", "lib"}) {
		t.Errorf("candidate row = %+v, want INFERRED and this repository's paths", got)
	}
	// The names records give a row: its node id, the ledger's folded form,
	// and the id of the rule compiled from it.
	for _, name := range []string{"dec:D161", "dec:d161", "k-d161-0"} {
		if id, ok := g.Resolve(name); !ok || id != "dec:D161" {
			t.Errorf("Resolve(%q) = %q, %v; want dec:D161", name, id, ok)
		}
	}
}

func TestGraph_Lessons(t *testing.T) {
	g := NewGraph("github.com/x/y", "c1")
	g.AddLessons([]learn.Lesson{
		{ID: "l1", Tier: learn.TierProven, Text: "one", ApprovedUnixMS: 50},
		{ID: "l2", Tier: learn.TierProbation, Text: "two", ApprovedUnixMS: 200},
		{ID: "l3", Tier: learn.TierProposed, Text: "three"},
		{ID: "l4", Tier: learn.TierDemoted, Text: "four", ApprovedUnixMS: 50},
		{ID: "l5", Tier: learn.TierProven, Text: "never approved"},
	}, func(ms int64) int64 {
		if ms > 100 {
			return 7
		}
		return 0
	})
	if len(g.Known()) != 2 {
		t.Fatalf("rows = %+v; want the two approved lessons in force", g.Known())
	}
	if k := known(t, g, "l1"); k.Tier != gad.Earned || k.Since != 0 {
		t.Errorf("proven lesson = %+v; want EARNED, held from the start", k)
	}
	if k := known(t, g, "l2"); k.Tier != gad.Inferred || k.Since != 7 {
		t.Errorf("probation lesson = %+v; want INFERRED since 7", k)
	}
	// A lesson the ledger imported from a row the graph holds is that row.
	g = NewGraph("github.com/x/y", "c1")
	g.Add(gad.Knowledge{ID: "les:B227"})
	g.AddLessons([]learn.Lesson{{ID: "les:b227", Tier: learn.TierProven, ApprovedUnixMS: 1}}, nil)
	if len(g.Known()) != 1 {
		t.Errorf("rows = %+v; want the graph's one", g.Known())
	}
}

func TestGraph_ANameTwoRowsShareIsNeither(t *testing.T) {
	g := NewGraph("github.com/x/y", "c1")
	g.Add(gad.Knowledge{ID: "les:A"}, "shared", "own-a")
	g.Add(gad.Knowledge{ID: "les:B"}, "Shared")
	if id, ok := g.Resolve("shared"); ok {
		t.Errorf("a name of two rows resolved to %q", id)
	}
	if id, _ := g.Resolve("OWN-A"); id != "les:A" {
		t.Errorf("own name = %q", id)
	}
	// The same row twice is one row, and its names stay its own.
	g.Add(gad.Knowledge{ID: "les:A", Claim: "again"}, "own-a")
	if id, ok := g.Resolve("own-a"); !ok || id != "les:A" || len(g.Known()) != 2 {
		t.Errorf("row added twice: %q %v, %d rows", id, ok, len(g.Known()))
	}
	if _, ok := g.Resolve(""); ok {
		t.Error("the empty name resolved")
	}
}

// What a reader asks of a path: the rows of one kind of following that cover
// it, by a pattern or by what they apply to.
func TestGraph_Covering(t *testing.T) {
	g := NewGraph("github.com/x/y", "")
	g.AddSpec(compiled(
		rule("kept", spec.ProtectPath, 0, func(r *spec.Rule) { r.Paths = []string{"ledger/"} }),
		rule("code", spec.ForbidCode, 0, func(r *spec.Rule) { r.Paths = []string{"ledger/"} }),
		rule("still", spec.Decision, 0, func(r *spec.Rule) {
			r.Predicate, r.AppliesTo = spec.PredicatePathsUntouched, []string{"g:github.com/x/y#unit:go:ledger", "g:github.com/o/z#file:ledger/b"}
		})))
	for rel, want := range map[string][]string{"ledger/a": {"rule:kept", "rule:still"}, "ledger/x/a": {"rule:kept"}, "a": nil} {
		if got := g.Covering(rel, gad.FollowLeave); !reflect.DeepEqual(got, want) {
			t.Errorf("Covering(%q) = %q, want %q", rel, got, want)
		}
	}
	if got := known(t, g, "rule:still").Paths; !reflect.DeepEqual(got, []string{"ledger"}) {
		t.Errorf("a decision's row names %q, want the unit's folder", got)
	}
}
