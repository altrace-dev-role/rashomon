package engine

import (
	"math"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
)

// The BR-RANK1 tests: production code before documentation before tests,
// wherever the brief orders files, units, symbols or lines, and the request's
// words and the repository's own weights in the rank.

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func inReach(graph.ID) bool { return false }

// TestBRRANK1_PathRole: a path is a test's or documentation's by a whole
// directory name, a mark before the extension or a test file's prefix, and
// production's otherwise; a test under a documentation directory is a test.
// Break: match part of a directory's name, and contest/ is a test.
func TestBRRANK1_PathRole(t *testing.T) {
	for want, paths := range map[pathClass][]string{
		roleProd: {"flag_groups.x", "src/app.x", "contest/a.x", "latest/a.x", "src/testing.x", "a/doc.x", "document/a.x",
			"a/attest_b.x", "src/tests.x", ""},
		roleDoc: {"doc/man_docs.x", "docs/conf.x", "examples/aliases/a.x", "site_docs/a.x", "api_doc/a.x", "pkg/Docs/a.x"},
		roleTest: {"test/a.x", "tests/unit/a.x", "a/__tests__/b.x", "a/testdata/b.x", "e2e/a.x", "bench/a.x", "benchmarks/a.x",
			"a/b_test.x", "a/b.test.x", "a/b_spec.x", "a/b.spec.x", "a/b_bench.x", "a/b.bench.x", "a/test_b.x", "a/conftest.x",
			"docs/tests/a.x", "Tests/A.x"},
	} {
		for _, p := range paths {
			if got := pathRole(p); got != want {
				t.Errorf("pathRole(%q) = %s, want %s", p, got, want)
			}
		}
	}
}

// TestBRRANK1_FileRoleReadsEachID: a file's, a unit's and a symbol's class is
// read off its id, another repository's too; a table is no file's. nodeRole
// takes a symbol's from the file that declares it, which can be a test in
// the unit it tests. Break: read a symbol by its id alone.
func TestBRRANK1_FileRoleReadsEachID(t *testing.T) {
	for id, want := range map[graph.ID]pathClass{
		graph.FileID("doc/a.x"):                                              roleDoc,
		graph.FileID("app/a.x"):                                              roleProd,
		graph.UnitID("x", "app/tests"):                                       roleTest,
		graph.UnitID("x", "docs"):                                            roleDoc,
		graph.UnitID("x", "app"):                                             roleProd,
		graph.SymID("x", "tests", "func", "a.b"):                             roleTest,
		graph.SymID("x", "app", "func", "a.b"):                               roleProd,
		graph.TableID("tests"):                                               roleProd,
		graph.GlobalID("host.example/org/web", graph.FileID("tests/a.x")):    roleTest,
		graph.GlobalID("host.example/tests/web", graph.FileID("app/main.x")): roleProd,
	} {
		if got := fileRole(id); got != want {
			t.Errorf("fileRole(%s) = %s, want %s", id, got, want)
		}
	}
	f := newFx()
	sym := f.sym(f.file("app", "app/core_test.x", fxC1), "app", "func", "core.check", fxC1, nil)
	if fileRole(sym) != roleProd || nodeRole(f.s, fxC1, sym) != roleTest {
		t.Errorf("%s: by its id %s, by its file %s; want prod, then test", sym, fileRole(sym), nodeRole(f.s, fxC1, sym))
	}
}

// TestBRRANK1_ATiedLineIsSettledByWhatItIs: on one score a documentation
// file sorted first by name comes after production, the better lexical match
// before the worse, and the line of more members before the line of fewer;
// the name settles only what is left. Break: go from the score to the name,
// and doc/man_docs leads flag_groups and _compat leads types.
func TestBRRANK1_ATiedLineIsSettledByWhatItIs(t *testing.T) {
	f := newFx()
	two := f.file("app", "app/two.x", fxC1)
	member := f.sym(two, "app", "func", "two.run", fxC1, nil)
	file := func(p string, lex float64) Candidate {
		id := graph.FileID(p)
		return Candidate{ID: id, Kind: "file", Score: 1, Lex: lex, PathRole: fileRole(id)}
	}
	for name, c := range map[string]struct {
		cands []Candidate
		want  []graph.ID
	}{
		"role": {[]Candidate{file("bench/a.x", 9), file("doc/man_docs.x", 9), file("flag_groups.x", 0)},
			[]graph.ID{"file:flag_groups.x", "file:doc/man_docs.x", "file:bench/a.x"}},
		"words": {[]Candidate{file("app/_compat.x", 0.1), file("app/types.x", 0.9)},
			[]graph.ID{"file:app/types.x", "file:app/_compat.x"}},
		"members": {[]Candidate{file("app/one.x", 0), file("app/two.x", 0), {ID: member, Kind: "sym", Score: 1}},
			[]graph.ID{"file:app/two.x", "file:app/one.x"}},
		"name": {[]Candidate{file("app/b.x", 0), file("app/a.x", 0)}, []graph.ID{"file:app/a.x", "file:app/b.x"}},
	} {
		lines, _ := Select(f.s, fxC1, c.cands)
		var got []graph.ID
		for _, l := range lines {
			got = append(got, l.Key)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: lines %v, want %v", name, got, c.want)
		}
	}
}

// ranked is the candidates of a neighborhood set by hand: each id a proven
// file at its distance.
func ranked(f *fx, at map[graph.ID]int, rows []ScopeRow, outside func(graph.ID) bool, weights *[5]float64) []Candidate {
	for id := range at {
		f.s.AssertNode(graph.Node{ID: id, Kind: "file", Tier: graph.Proven, Conf: 1, Rev: fxC1})
	}
	return Rank(f.s, Neighborhood{Rev: fxC1, Distance: at}, rows, outside, weights)
}

// TestBRRANK1_TheScoreHoldsTheWordsAndTheRole: a candidate's score is its
// base, its share of the best lexical score at LexWeight and its bonuses, at
// its role's weight. Break: leave the words out, or the role.
func TestBRRANK1_TheScoreHoldsTheWordsAndTheRole(t *testing.T) {
	f := newFx()
	prod, doc := graph.FileID("web/app.x"), graph.FileID("docs/app.x")
	f.edge("les:1", graph.AppliesTo, prod, fxC1, nil)
	f.edge("les:1", graph.AppliesTo, doc, fxC1, nil)
	rows := []ScopeRow{{ID: "file:unreached.x", Score: 2}, {ID: prod, Score: 1}, {ID: doc, Score: 1}}
	cands := ranked(f, map[graph.ID]int{prod: 1, doc: 1}, rows, func(graph.ID) bool { return true }, nil)
	const sum = 0.5 + 0.35*0.5 + 0.5 + 0.5
	if len(cands) != 2 || cands[0].ID != prod || !near(cands[0].Score, sum) || !near(cands[1].Score, 0.45*sum) {
		t.Errorf("candidates %+v, want %s at %.3f, then %s at %.3f", cands, prod, sum, doc, 0.45*sum)
	}
}

// TestBRRANK1_TheRepositorysWeightsScoreTheFeatures: with weights set the
// score is their dot product with closeness, freshness, evidence, authority
// and usefulness, each weight a power of two so each feature shows; the role
// still weighs it, and a score below zero is no gain to a test. Break: rank
// by the shipped sum whatever the weights, or multiply a loss by the role.
func TestBRRANK1_TheRepositorysWeightsScoreTheFeatures(t *testing.T) {
	f := newFx()
	prod, doc := graph.FileID("web/app.x"), graph.FileID("docs/app.x")
	f.edge("les:1", graph.AppliesTo, prod, fxC1, nil)
	rows := []ScopeRow{{ID: "file:unreached.x", Score: 2}, {ID: prod, Score: 1}}
	cands := ranked(f, map[graph.ID]int{prod: 1, doc: 0}, rows, func(id graph.ID) bool { return id == prod }, &[5]float64{1, 2, 4, 8, 16})
	// prod: 1*0.5 + 2*1 + 4*0.5 + 8*1 + 16*1; doc: (1*1 + 2*1 + 4*0 + 8*1 + 16*0) at a documentation file's weight.
	if len(cands) != 2 || cands[0].ID != prod || !near(cands[0].Score, 28.5) || !near(cands[1].Score, 11*0.45) {
		t.Errorf("candidates %+v, want %s at 28.5, then %s at %.2f", cands, prod, doc, 11*0.45)
	}
	for tier, want := range map[graph.Tier]float64{graph.Proven: 1, graph.Declared: 1, graph.Algorithmic: 0.7, graph.Observed: 0.7, graph.Inferred: 0.3} {
		if got := rankFeatures(Candidate{Tier: tier}, 0)[3]; got != want {
			t.Errorf("the authority of a %s record = %v, want %v", tier, got, want)
		}
	}
	test := graph.FileID("a/tests/app.x")
	cands = ranked(newFx(), map[graph.ID]int{prod: 0, test: 0}, nil, inReach, &[5]float64{-1})
	if len(cands) != 2 || cands[0].ID != prod || !near(cands[0].Score, -1) || cands[1].Score >= -1 {
		t.Errorf("under a negative weight: %+v, want %s at -1 before the test below it", cands, prod)
	}
}

// TestBRRANK1_AMatchPastTheSeedsKeepsItsWords: a node the request's words
// scored keeps its lexical score as a candidate whether or not it was among
// the MaxSeeds that seeded. Break: hand Rank the seeds alone, and a neighbor
// the words also hit reads as one they missed.
func TestBRRANK1_AMatchPastTheSeedsKeepsItsWords(t *testing.T) {
	var files []synFile
	for _, w := range []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel", "india"} {
		files = append(files, synFile{"app", "app/purge_" + w + ".py", []synSym{fn("purge_" + w)}})
	}
	g := synth(t, files, nil, nil)
	b := Build(g, graph.RevCommit(graphtest.Commit), "fix purge_alpha in the app.", Options{unitRule: noUnitRule})
	row := map[graph.ID]ScopeRow{}
	for _, r := range b.Rows {
		row[r.ID] = r
	}
	past := 0
	for _, c := range b.Candidates {
		if c.Lex != row[c.ID].Score {
			t.Errorf("%s: lex %v, want its scope score %v", c.ID, c.Lex, row[c.ID].Score)
		}
		if c.Lex > 0 && !row[c.ID].Seed {
			past++
		}
	}
	if len(b.Seeds) != MaxSeeds || past == 0 {
		t.Errorf("%d seeds and %d scored candidates past them; the fixture needs %d and one at least", len(b.Seeds), past, MaxSeeds)
	}
}

// TestBRRANK1_ATestScoresUnderTheCodeItRepeats: two files the request's words
// hit alike score by role, the test at its share. Break: score by words
// alone, and the tests of a thing fill the seeds.
func TestBRRANK1_ATestScoresUnderTheCodeItRepeats(t *testing.T) {
	g := synth(t, []synFile{{"app", "app/tests/purge.py", nil}, {"app", "app/zebra/purge.py", nil}}, nil, nil)
	_, rows, _ := Scope(g, graph.RevCommit(graphtest.Commit), "purge", Options{})
	if len(rows) != 2 || rows[0].ID != graph.FileID("app/zebra/purge.py") || !near(rows[1].Score, 0.35*rows[0].Score) {
		t.Errorf("rows %+v, want the code first and the test at 0.35 of it", rows)
	}
}

// TestBRRANK1_ATiedUnitIsTheProductionOne: two units that claim a phrase alike
// are told apart by what they are for, not refused; and of a unit's nodes
// that cover it alike the production one leads. Break: refuse the tie, or
// order the nodes by id.
func TestBRRANK1_ATiedUnitIsTheProductionOne(t *testing.T) {
	rev := graph.RevCommit(graphtest.Commit)
	units := func(files ...synFile) []UnitPick {
		g := synth(t, files, nil, nil)
		c := scan(g, rev)
		toks := Tokens("purge sessions")
		return Units(g, c, toks, nil, c.weights(toks, false))
	}
	picks := units(synFile{"examples", "examples/sweep.py", []synSym{fn("purge_sessions")}},
		synFile{"web", "web/sweep.py", []synSym{fn("purge_sessions")}})
	if len(picks) != 2 || picks[0].Path != "web" || picks[0].Refused != "" {
		t.Errorf("picks %+v, want web, not refused", picks)
	}
	picks = units(synFile{"app", "app/docs/purge_sessions.py", nil}, synFile{"app", "app/web/purge_sessions.py", nil})
	want := []graph.ID{graph.FileID("app/web/purge_sessions.py"), graph.FileID("app/docs/purge_sessions.py")}
	if len(picks) != 1 || !slices.Equal(picks[0].Nodes, want) {
		t.Errorf("picks %+v, want one with nodes %v", picks, want)
	}
}

// consumed is a store unit whose load_rows a guide, a benchmark and the
// production app call, and whose flush_all a worker calls: production that no
// target symbol reaches. The guide calls both.
func consumed(t *testing.T) *graph.Store {
	return synth(t, []synFile{
		{"store", "store/loader.py", []synSym{fn("load_rows"), fn("flush_all")}},
		{"a_docs", "a_docs/guide.py", []synSym{fn("guide")}},
		{"bench", "bench/speed.py", []synSym{fn("speed")}},
		{"web", "web/app.py", []synSym{fn("render")}},
		{"worker", "worker/run.py", []synSym{fn("run")}},
	}, [][2]string{
		{"a_docs/guide.py#guide", "store/loader.py#load_rows"},
		{"a_docs/guide.py#guide", "store/loader.py#flush_all"},
		{"bench/speed.py#speed", "store/loader.py#load_rows"},
		{"web/app.py#render", "store/loader.py#load_rows"},
		{"worker/run.py#run", "store/loader.py#flush_all"},
	}, nil)
}

// TestBRRANK1_ConsumersNameProductionFirst: the consumers of the target, the
// unit line's list and the lines of a unit's brief each name production, then
// documentation, then tests, before edges and names are asked. Break: any of
// the three by its old order, and the guide or the benchmark leads the app.
func TestBRRANK1_ConsumersNameProductionFirst(t *testing.T) {
	g, rev := consumed(t), graph.RevCommit(graphtest.Commit)
	guide, speed, app, worker := graph.FileID("a_docs/guide.py"), graph.FileID("bench/speed.py"), graph.FileID("web/app.py"), graph.FileID("worker/run.py")
	r := Roles{Path: "store", Target: Tokens("load rows"), Targets: []graph.ID{graph.SymID(synLang, "store", "func", "loader.load_rows")}}
	role, unit := consumers(g, scan(g, rev), r, nil, inReach)
	if got, want := files(role), []graph.ID{app, guide, speed}; !slices.Equal(got, want) {
		t.Errorf("the target's consumers %v, want %v", got, want)
	}
	if want := []graph.ID{app, worker, guide, speed}; !slices.Equal(unit, want) {
		t.Errorf("the unit's consumers %v, want %v", unit, want)
	}
	id := graph.UnitID(synLang, "store")
	var lines []graph.ID
	for _, l := range consumerLines(g, rev, id, unitTargets(g, rev, id)) {
		lines = append(lines, l.Key)
	}
	if want := []graph.ID{app, worker, guide, speed}; !slices.Equal(lines, want) {
		t.Errorf("the unit brief's consumer lines %v, want %v", lines, want)
	}
}

// TestBRRANK1_AnImporterReadTwiceKeepsTheProven: a file that imports the
// target's file by one reader and its module, proven, by another is listed
// once, as proven, whichever is read first; an importer in another repository
// is listed and never proven, as dependents has it. Break: keep the first
// import read, or take another repository's tier as this one's.
func TestBRRANK1_AnImporterReadTwiceKeepsTheProven(t *testing.T) {
	b := newImpactGraph(t)
	b.file("app/core/f.x", "calls", "f")
	b.file("web/w.x", "calls")
	b.file("web/y.x", "calls")
	foreign := b.node(graph.GlobalID("host.example/org/web", graph.FileID("web/z.x")), "foreign")
	file, mod := graph.FileID("app/core/f.x"), graph.SymID("x", "app/core", "mod", "core/f")
	b.edge(file, graph.Declares, mod, graph.Algorithmic)
	b.edge(graph.FileID("web/w.x"), graph.Imports, file, graph.Algorithmic)
	b.edge(graph.FileID("web/w.x"), graph.Imports, mod, graph.Proven)
	b.edge(graph.FileID("web/y.x"), graph.Imports, file, graph.Proven)
	b.edge(graph.FileID("web/y.x"), graph.Imports, mod, graph.Algorithmic)
	b.edge(foreign, graph.Imports, mod, graph.Proven)
	type row struct {
		via    graph.ID
		proven bool
	}
	want := map[graph.ID]row{graph.FileID("web/w.x"): {mod, true}, graph.FileID("web/y.x"): {file, true}, foreign: {mod, false}}
	got := b.impact("f").Importers
	if len(got) != len(want) {
		t.Errorf("%d importers %+v, want %d", len(got), got, len(want))
	}
	for _, d := range got {
		if w, ok := want[d.ID]; !ok || w != (row{d.Via, d.Proven}) {
			t.Errorf("importer %+v, want %+v", d, w)
		}
	}
}

// TestBRRANK1_ImportersAreInNoCount: who imports the target's module, its
// file or its unit is listed apart, each once, production before tests; the
// target's own file and an inferred import are not. No figure, dependent or
// gap changes for them. Break: count an import as a use, and a file that
// imports the module and never calls the target raises its fan-in.
func TestBRRANK1_ImportersAreInNoCount(t *testing.T) {
	b := newImpactGraph(t)
	f := b.file("app/core/f.x", "calls", "f")
	b.edge(b.file("app/core/a.x", "calls", "a"), graph.Calls, f, graph.Proven)
	for _, p := range []string{"app/tests/t.x", "guess/g.x", "pkg/i.x", "web/w.x", "zed/u.x"} {
		b.file(p, "calls")
	}
	file, unit, mod := graph.FileID("app/core/f.x"), graph.UnitID("x", "app/core"), graph.SymID("x", "app/core", "mod", "core/f")
	b.edge(file, graph.Declares, mod, graph.Algorithmic)
	b.edge(unit, graph.Contains, file, graph.Algorithmic)
	before := b.impact("f")
	if len(before.Importers) != 0 {
		t.Fatalf("importers %+v before any import", before.Importers)
	}
	wantFigure(t, "FanIn", before.FanIn, exact(1, 1))

	b.edge(file, graph.Imports, mod, graph.Algorithmic)
	b.edge(graph.FileID("app/tests/t.x"), graph.Imports, mod, graph.Algorithmic)
	b.edge(graph.FileID("guess/g.x"), graph.Imports, mod, graph.Inferred)
	b.edge(graph.FileID("pkg/i.x"), graph.Imports, file, graph.Algorithmic)
	b.edge(graph.FileID("web/w.x"), graph.Imports, mod, graph.Algorithmic)
	b.edge(graph.FileID("web/w.x"), graph.Imports, unit, graph.Algorithmic)
	b.edge(graph.FileID("zed/u.x"), graph.Imports, unit, graph.Algorithmic)
	after := b.impact("f")
	var got []graph.ID
	for _, d := range after.Importers {
		got = append(got, d.ID)
		if d.Pred != graph.Imports || d.File != d.ID || d.Proven || d.Stale {
			t.Errorf("importer %+v, want an unproven, current import from its own file", d)
		}
	}
	if want := []graph.ID{"file:pkg/i.x", "file:web/w.x", "file:zed/u.x", "file:app/tests/t.x"}; !slices.Equal(got, want) {
		t.Errorf("importers %v, want %v", got, want)
	}
	wantFigure(t, "FanIn", after.FanIn, before.FanIn)
	wantFigure(t, "FanOut", after.FanOut, before.FanOut)
	wantFigure(t, "Reach", after.Reach, before.Reach)
	if !slices.Equal(directIDs(after), directIDs(before)) || len(after.Gaps) != len(before.Gaps) {
		t.Errorf("dependents %v and %d gaps, want them as before: %v and %d", directIDs(after), len(after.Gaps), directIDs(before), len(before.Gaps))
	}
}
