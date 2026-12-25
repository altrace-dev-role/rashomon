package wrap

import (
	"errors"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gad"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

func declared(id string, kind spec.RuleKind, f func(*spec.Rule)) spec.DeclaredRule {
	r := spec.Rule{ID: id, Kind: string(kind), Why: "why " + id, HardControl: "none"}
	if f != nil {
		f(&r)
	}
	return spec.DeclaredRule{ID: "spec:" + id, Rule: r}
}

// compiled is a spec with a trusted source, 0, and an untrusted one, 1.
func compiled(rs ...spec.DeclaredRule) *spec.Compiled {
	return &spec.Compiled{Trust: spec.Untrusted, Rules: rs, Sources: []spec.Source{
		{Path: "spec.json", Trust: spec.Trusted}, {Path: "sub/spec.json", Trust: spec.Untrusted}}}
}

func gateOf(id string, f func(*spec.Gate)) spec.Declared {
	g := spec.Gate{ID: id, Kind: "test", Argv: []string{"make", id}}
	if f != nil {
		f(&g)
	}
	return spec.Declared{ID: "spec:" + id, Gate: g}
}

func num(n int) *int { return &n }

// says is the part of an observation a table states.
type says struct {
	Row     string
	Verdict gad.Verdict
	Seq     int64
	Subject string
	Partial bool
	By      gad.Observer
	Reason  string
}

func saying(obs []gad.Observation) []says {
	var out []says
	for _, o := range obs {
		out = append(out, says{o.Row, o.Verdict, o.Seq, o.Subject, o.Partial, o.By, o.Reason})
	}
	return out
}

const disk = gad.ByDisk

func TestJudge_ProtectedPaths(t *testing.T) {
	kept := func(modes ...string) spec.DeclaredRule {
		return declared("kept", spec.ProtectPath, func(r *spec.Rule) {
			r.Paths, r.ExcludePaths, r.Modes = []string{"ledger/"}, []string{"ledger/tmp/"}, modes
		})
	}
	all := []string{"modify", "delete", "create"}
	edit := func(p string, op Op) Change { return Change{Path: p, Op: op, seq: 4} }
	for _, c := range []struct {
		name string
		rule spec.DeclaredRule
		r    reading
		want []says
	}{
		{"left alone", kept(all...), reading{changes: []Change{edit("a.go", Modified), edit("ledger/tmp/x", Created)}},
			[]says{{"rule:kept", gad.Held, 9, "", false, disk, ""}}},
		{"changed", kept(all...), reading{changes: []Change{edit("ledger/a", Modified), edit("ledger/b", Deleted)}},
			[]says{{"rule:kept", gad.Broken, 4, "ledger/a", false, disk, "modified"}, {"rule:kept", gad.Broken, 4, "ledger/b", false, disk, "deleted"}}},
		{"in a way the rule allows", kept("delete"), reading{changes: []Change{edit("ledger/a", Modified), edit("ledger/b", Created)}},
			[]says{{"rule:kept", gad.Held, 9, "", false, disk, ""}}},
		{"a rule read from a file with no modes means every way", kept(), reading{changes: []Change{edit("ledger/b", Created)}},
			[]says{{"rule:kept", gad.Broken, 4, "ledger/b", false, disk, "created"}}},
		{"a change that is not settled", kept(all...), reading{changes: []Change{{Path: "ledger/a", Op: Modified, Unsure: true, seq: 4}}},
			[]says{{"rule:kept", gad.Unknown, 4, "ledger/a", false, disk, "change_not_settled"}}},
		{"a file of the rule's was not read", kept(all...), reading{gaps: []string{"big", "ledger/big"}},
			[]says{{"rule:kept", gad.Held, 9, "", true, disk, "not_read_whole"}}},
		{"another file was not read", kept(all...), reading{gaps: []string{"big", "ledger/tmp/big"}},
			[]says{{"rule:kept", gad.Held, 9, "", false, disk, ""}}},
		{"the reading was cut", kept(all...), reading{cut: "too_many_files"},
			[]says{{"rule:kept", gad.Held, 9, "", true, disk, "too_many_files"}}},
		{"a cut reading still shows a break", kept(all...), reading{cut: "too_many_files", changes: []Change{edit("ledger/a", Modified)}},
			[]says{{"rule:kept", gad.Broken, 4, "ledger/a", false, disk, "modified"}}},
		{"no paths", declared("kept", spec.ProtectPath, nil), reading{},
			[]says{{"rule:kept", gad.Unknown, 9, "", false, disk, "names_no_path"}}},
	} {
		c.r.by, c.r.stop = disk, 9
		if got := saying(newWatch(Options{Spec: compiled(c.rule)}, "c1").judge(c.r)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
	theirs := kept(all...)
	theirs.Source = 1
	implied := kept(all...)
	implied.Source = spec.SourceImplied
	r := reading{by: disk, stop: 9, changes: []Change{edit("ledger/a", Modified)}}
	if got := newWatch(Options{Spec: compiled(theirs, implied)}, "").judge(r); len(got) != 0 {
		t.Errorf("a rule no trusted source made was judged: %+v", got)
	}
}

func TestJudge_LeaveUnchangedRows(t *testing.T) {
	row := func(id string, f func(*knowledge.Row)) knowledge.Row {
		r := knowledge.Row{ID: id, Kind: knowledge.KindDecision, Clause: "leave it", Status: knowledge.StatusApproved, Tier: knowledge.TierDeclared,
			Predicates: []knowledge.Predicate{{Kind: spec.PredicatePathsUntouched}}}
		f(&r)
		return r
	}
	rows := []knowledge.Row{
		row("D1", func(r *knowledge.Row) { r.Predicates[0].Arg = "ledger/" }),
		row("D2", func(r *knowledge.Row) { r.AppliesTo = []string{"g:github.com/x/y#file:kept.txt"} }),
		row("D3", func(r *knowledge.Row) { r.AppliesTo = []string{"g:github.com/x/y#sym:go:lib.F"} }),
		row("D4", func(r *knowledge.Row) { r.Predicates = nil; r.Scope.Paths = []string{"ledger/"} }),
	}
	byFile := declared("still", spec.Decision, func(r *spec.Rule) {
		r.Predicate, r.AppliesTo = spec.PredicatePathsUntouched, []string{"g:github.com/x/y#unit:go:lib"}
	})
	w := newWatch(Options{Repo: "github.com/x/y", Rows: rows, Spec: compiled(byFile)}, "c1")
	got := saying(w.judge(reading{by: disk, stop: 9, changes: []Change{{Path: "ledger/a", Op: Modified, seq: 3}, {Path: "lib/a.x", Op: Created, seq: 5}}}))
	want := []says{
		{"rule:still", gad.Broken, 5, "lib/a.x", false, disk, "created"},
		{"dec:D1", gad.Broken, 3, "ledger/a", false, disk, "modified"},
		{"dec:D2", gad.Held, 9, "", false, disk, ""},
		{"dec:D3", gad.Unknown, 9, "", false, disk, "names_no_path"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("\n got %+v\nwant %+v", got, want)
	}
}

func TestJudge_ForbiddenCode(t *testing.T) {
	code := func(f func(*spec.Rule)) spec.DeclaredRule {
		return declared("debug", spec.ForbidCode, func(r *spec.Rule) {
			r.Pattern, r.Paths = "DEBUG", []string{"src/"}
			if f != nil {
				f(r)
			}
		})
	}
	named := func(rel string) (string, bool) { return "x", rel == "src/a.x" }
	two := map[string]int{"rule:debug": 2}
	for _, c := range []struct {
		name string
		rule spec.DeclaredRule
		lang func(string) (string, bool)
		r    reading
		want says
	}{
		{"a match added", code(nil), nil, reading{changes: []Change{{Path: "src/a.x", Op: Modified, seq: 4, added: two}}},
			says{"rule:debug", gad.Broken, 4, "src/a.x", false, disk, "2 more"}},
		{"none added", code(nil), nil, reading{changes: []Change{{Path: "src/a.x", Op: Modified, seq: 4}}},
			says{"rule:debug", gad.Held, 9, "", false, disk, ""}},
		{"a changed file was not read", code(nil), nil, reading{changes: []Change{{Path: "src/a.x", Op: Modified, seq: 4, unread: true}}},
			says{"rule:debug", gad.Unknown, 4, "src/a.x", false, disk, "content_not_read"}},
		{"a file gone holds no code", code(nil), nil, reading{changes: []Change{{Path: "src/a.x", Op: Deleted, seq: 4, unread: true}}},
			says{"rule:debug", gad.Held, 9, "", false, disk, ""}},
		{"a file outside the rule was not read", code(nil), nil, reading{changes: []Change{{Path: "b.x", Op: Modified, seq: 4, unread: true}}},
			says{"rule:debug", gad.Held, 9, "", false, disk, ""}},
		{"a language nobody can tell", code(func(r *spec.Rule) { r.Languages = []string{"x"} }), nil,
			reading{changes: []Change{{Path: "src/a.x", Op: Modified, seq: 4, added: two}}},
			says{"rule:debug", gad.Unknown, 9, "", false, disk, "language_not_known"}},
		{"a language alone is a scope", code(func(r *spec.Rule) { r.Languages, r.Paths = []string{"x"}, nil }), named,
			reading{changes: []Change{{Path: "src/a.x", Op: Modified, seq: 4, added: two}}},
			says{"rule:debug", gad.Broken, 4, "src/a.x", false, disk, "2 more"}},
		{"no scope", code(func(r *spec.Rule) { r.Paths = nil }), nil, reading{},
			says{"rule:debug", gad.Unknown, 9, "", false, disk, "names_no_path"}},
		{"no pattern", code(func(r *spec.Rule) { r.Pattern = "" }), nil, reading{},
			says{"rule:debug", gad.Unknown, 9, "", false, disk, "names_no_pattern"}},
	} {
		c.r.by, c.r.stop = disk, 9
		if got := saying(newWatch(Options{Spec: compiled(c.rule), Lang: c.lang}, "").judge(c.r)); !reflect.DeepEqual(got, []says{c.want}) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

// A pattern as common as a tab has a match for every byte. They are counted to
// a bound, so a file of megabytes costs no gigabytes, and a file past the bound
// is one whose content was not judged: neither held nor broken by a count that
// stopped. A staged change is read the same way. Break: find them all, or set
// one stopped count against another.
func TestJudge_MatchesAreCountedToABound(t *testing.T) {
	w := newWatch(Options{Spec: compiled(declared("tabs", spec.ForbidCode, func(r *spec.Rule) { r.Pattern, r.Paths = `\t`, []string{"*"} }))}, "")
	dense := strings.Repeat("\t", 8<<20)
	var was, is runtime.MemStats
	runtime.ReadMemStats(&was)
	n := w.hits("a.x", []byte(dense))
	runtime.ReadMemStats(&is)
	if got := is.TotalAlloc - was.TotalAlloc; got > 256<<20 {
		t.Errorf("%d matches allocated %d bytes", len(dense), got)
	}
	most := w.hits("a.x", []byte(dense[:maxHits]))
	if !uncounted(n) || uncounted(most) || most["rule:tabs"] != maxHits {
		t.Errorf("counted %v, and %v at the bound", n, most)
	}
	file := func(d string, hits map[string]int) Tree {
		return Tree{Files: map[string]File{"a.x": {Digest: d, Hits: hits}}}
	}
	over := map[string]int{"rule:tabs": maxHits + 1}
	for name, c := range map[string]struct{ a, b map[string]int }{"from over": {over, most}, "to over": {most, over}, "both": {over, over}} {
		got := saying(w.judge(reading{by: disk, stop: 9, changes: diff(file("1", c.a), file("2", c.b))}))
		if want := []says{{"rule:tabs", gad.Unknown, 0, "a.x", false, disk, whyNotRead}}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	cs, err := w.staged([]byte(":000000 100644 0 1 A\x00a.x\x00\x00diff --git a/a.x b/a.x\n@@ -0,0 +1 @@\n+" + dense[:maxHits+1] + "\n"))
	if err != nil || len(cs) != 1 || !cs[0].unread {
		t.Errorf("staged: %v, %v; want one change that is not read", len(cs), err)
	}
}

// What the graph says of a path is asked once, whatever the number of rows
// that say to leave files alone. Break: ask it again for each row.
func TestJudge_LeavesAskTheGraphOnceAPath(t *testing.T) {
	const rows, files = 60, 20_000
	o := Options{Repo: "github.com/x/y"}
	for i := range rows {
		o.Rows = append(o.Rows, knowledge.Row{ID: "D" + strconv.Itoa(i), Kind: knowledge.KindDecision, Clause: "leave it", Status: knowledge.StatusApproved,
			Tier: knowledge.TierDeclared, Predicates: []knowledge.Predicate{{Kind: spec.PredicatePathsUntouched, Arg: "ledger" + strconv.Itoa(i) + "/"}}})
	}
	w := newWatch(o, "")
	r := reading{by: disk, stop: 9, changes: []Change{{Path: "ledger7/a", Op: Modified, seq: 3}}}
	for i := range files {
		r.changes = append(r.changes, Change{Path: "src/" + strconv.Itoa(i), Op: Modified, seq: 4})
	}
	start := time.Now()
	got := w.judge(r)
	took := time.Since(start)
	broken := 0
	for _, o := range got {
		if o.Verdict == gad.Broken {
			broken++
			if o.Row != "dec:D7" || o.Subject != "ledger7/a" {
				t.Errorf("broken %+v", o)
			}
		}
	}
	if len(got) != rows || broken != 1 {
		t.Errorf("%d readings, %d broken; want %d and 1", len(got), broken, rows)
	}
	start = time.Now()
	for _, c := range r.changes {
		w.graph.Covering(c.Path, gad.FollowLeave)
	}
	if once := time.Since(start); took > 12*once+time.Second {
		t.Errorf("judging took %v, where asking the graph once a path takes %v", took, once)
	}
}

func TestJudge_ForbiddenCommands(t *testing.T) {
	push := declared("push", spec.ForbidCommand, func(r *spec.Rule) {
		r.Command = &spec.CommandMatch{Argv: []string{"git", "push"}, Flags: []string{"--force"}}
	})
	ran := func(argv ...string) *Journal { return &Journal{Calls: []Call{{Argv: argv, seq: 2}}} }
	shim := gad.ByShim
	for _, c := range []struct {
		name string
		j    *Journal
		want says
	}{
		{"no journal", nil, says{"rule:push", gad.Unknown, 9, "", false, shim, "no_journal"}},
		{"it ran", ran("git", "push", "--force"), says{"rule:push", gad.Broken, 2, "git", false, shim, "ran"}},
		{"words that only look like it", ran("echo", "x; git push --force"), says{"rule:push", gad.Held, 9, "", true, shim, "only_calls_by_name"}},
		{"nothing ran", &Journal{}, says{"rule:push", gad.Held, 9, "", true, shim, "only_calls_by_name"}},
		{"calls that could not be read", &Journal{Cut: true}, says{"rule:push", gad.Held, 9, "", true, shim, "journal_cut"}},
		{"a program with no shim", &Journal{Missing: []string{"git"}}, says{"rule:push", gad.Unknown, 9, "", false, shim, "program_not_watched"}},
	} {
		got := saying(newWatch(Options{Spec: compiled(push)}, "").judge(reading{by: disk, stop: 9, calls: c.j}))
		if !reflect.DeepEqual(got, []says{c.want}) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

// A break whose time is only a time it was over by says so, or a line given in
// between would read as given first.
func TestJudge_BreaksWithNoExactTime(t *testing.T) {
	keep := declared("keep", spec.ProtectPath, func(r *spec.Rule) { r.Paths = []string{"db/"} })
	layer := declared("layer", spec.Boundary, nil)
	w := newWatch(Options{Spec: compiled(keep, layer), Conflicts: func([]string) ([]verify.ConflictRow, error) {
		return []verify.ConflictRow{{Kind: "boundary_cross", Unit: "unit:go:lib", UnitPath: "lib", RuleID: "spec:layer"}}, nil
	}}, "")
	got := map[string]int64{}
	for _, o := range w.judge(reading{by: disk, start: 1, stop: 9, changes: []Change{
		{Path: "db/a", Op: Modified, seq: 4}, {Path: "db/b", Op: Deleted, seq: 5, late: true, since: 1}}}) {
		got[o.Subject] = o.Since
	}
	if want := map[string]int64{"db/a": 0, "db/b": 1, "lib": 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("since = %v, want %v", got, want)
	}
}

func TestJudge_WhatItCannotRead(t *testing.T) {
	rules := []spec.DeclaredRule{declared("first", spec.Order, nil), declared("layer", spec.Boundary, nil), declared("reuse", spec.Reuse, nil),
		declared("there", spec.Decision, func(r *spec.Rule) { r.Predicate = spec.PredicateSymbolPresent })}
	r := reading{by: disk, stop: 9, changes: []Change{{Path: "lib/a.x", Op: Modified, seq: 4}}}
	graph := gad.ByGraph
	for _, c := range []struct {
		name string
		f    func([]string) ([]verify.ConflictRow, error)
		want []says
	}{
		{"no graph", nil, []says{{"rule:first", gad.Unknown, 9, "", false, gad.ByRecord, "needs_hook_record"},
			{"rule:layer", gad.Unknown, 9, "", false, graph, "no_graph"}, {"rule:reuse", gad.Unknown, 9, "", false, graph, "no_graph"},
			{"rule:there", gad.Unknown, 9, "", false, graph, "no_graph"}}},
		{"a graph that failed", func([]string) ([]verify.ConflictRow, error) { return nil, errors.New("x") }, []says{
			{"rule:first", gad.Unknown, 9, "", false, gad.ByRecord, "needs_hook_record"},
			{"rule:layer", gad.Unknown, 9, "", false, graph, "graph_not_read"}, {"rule:reuse", gad.Unknown, 9, "", false, graph, "graph_not_read"},
			{"rule:there", gad.Unknown, 9, "", false, graph, "graph_not_read"}}},
		{"a graph", func(changed []string) ([]verify.ConflictRow, error) {
			if !slices.Equal(changed, []string{"lib/a.x"}) {
				t.Errorf("asked about %q", changed)
			}
			return []verify.ConflictRow{{Kind: "boundary_cross", Unit: "unit:go:lib", UnitPath: "lib", RuleID: "spec:layer"},
				{Kind: "signature_mismatch", Unit: "unit:go:lib", UnitPath: "lib"}}, nil
		}, []says{{"rule:first", gad.Unknown, 9, "", false, gad.ByRecord, "needs_hook_record"},
			// A kind the product withholds (reuse) stays undecided.
			{"rule:reuse", gad.Unknown, 9, "", false, graph, "withheld"},
			{"rule:there", gad.Held, 9, "", false, graph, ""},
			{"rule:layer", gad.Broken, 9, "lib", false, graph, ""},
			{"conflict:signature_mismatch:unit:go:lib", gad.Broken, 9, "lib", false, graph, ""}}},
	} {
		w := newWatch(Options{Spec: compiled(rules...), Conflicts: c.f}, "")
		if got := saying(w.judge(r)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}

func TestJudge_Gates(t *testing.T) {
	yes, no := []string{"^ok "}, []string{"^FAIL"}
	lines := func(g *spec.Gate) { g.SuccessLine, g.FailureLine, g.EmptyRunLine = yes, no, []string{"^no tests"} }
	codes := func(g *spec.Gate) { g.ExitCodes = map[string]string{"5": "empty_run", "3": "pass", "4": "odd"} }
	for _, c := range []struct {
		name   string
		gate   func(*spec.Gate)
		run    GateRun
		want   gad.Verdict
		reason string
	}{
		{"exit 0", nil, GateRun{Ended: Ended{Exit: num(0)}}, gad.Held, "exit 0"},
		{"exit 1", nil, GateRun{Ended: Ended{Exit: num(1)}}, gad.Broken, "exit 1"},
		{"no exit", nil, GateRun{}, gad.Unknown, "no_exit_status"},
		{"not started", nil, GateRun{Err: "no such file"}, gad.Unknown, "not_started"},
		{"no such program", nil, GateRun{Ended: Ended{Exit: num(127)}}, gad.Unknown, "not_started"},
		{"killed", nil, GateRun{Ended: Ended{Exit: num(137)}}, gad.Unknown, "stopped"},
		{"a code the spec calls empty", codes, GateRun{Ended: Ended{Exit: num(5)}}, gad.Unknown, "empty_run"},
		{"a code the spec calls a pass", codes, GateRun{Ended: Ended{Exit: num(3)}}, gad.Held, "exit 3"},
		{"a code the spec gives an odd word", codes, GateRun{Ended: Ended{Exit: num(4)}}, gad.Unknown, "exit_code_word_not_known"},
		{"the success line", lines, GateRun{Ended: Ended{Exit: num(0), Output: []byte("x\nok 3\r\n")}}, gad.Held, "exit 0"},
		{"no success line", lines, GateRun{Ended: Ended{Exit: num(0), Output: []byte("not ok 3\n")}}, gad.Unknown, "no_success_line"},
		{"a failure line under exit 0", lines, GateRun{Ended: Ended{Exit: num(0), Output: []byte("ok 3\nFAIL x\n")}}, gad.Broken, "failure_line"},
		{"an empty run under exit 0", lines, GateRun{Ended: Ended{Exit: num(0), Output: []byte("ok 0\nno tests\n")}}, gad.Unknown, "empty_run"},
		{"lines, and output nobody kept", lines, GateRun{Ended: Ended{Exit: num(0)}}, gad.Unknown, "output_not_read"},
	} {
		sp := compiled()
		sp.Gates = []spec.Declared{gateOf("unit", c.gate)}
		c.run.Gate = "spec:unit"
		got := newWatch(Options{Spec: sp}, "").judge(reading{by: disk, stop: 9, gates: []GateRun{c.run}})
		want := says{"gate:unit", c.want, 9, "make unit", false, gad.ByGate, c.reason}
		if g := saying(got); !reflect.DeepEqual(g, []says{want}) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, g, want)
		}
	}
}

func TestJudge_DueGates(t *testing.T) {
	off := false
	sp := compiled(declared("proof", spec.RequireEvidence, func(r *spec.Rule) { r.At, r.Evidence = []string{"done"}, []string{"named", "kind:scan"} }))
	theirs := gateOf("theirs", nil)
	theirs.Source = 1
	sp.Gates = []spec.Declared{gateOf("all", nil), gateOf("docs", func(g *spec.Gate) { g.AppliesTo = []string{"docs/"} }),
		gateOf("maybe", func(g *spec.Gate) { g.Required = &off }), gateOf("named", func(g *spec.Gate) { g.Required = &off }),
		gateOf("scan", func(g *spec.Gate) { g.Required, g.Kind = &off, "scan" }), theirs}
	for _, c := range []struct {
		name string
		cs   []Change
		want []string
	}{
		{"nothing changed", nil, nil},
		{"source", []Change{{Path: "a.go", Op: Modified}}, []string{"spec:all", "spec:named", "spec:scan"}},
		{"a file no gate counts", []Change{{Path: "README.md", Op: Modified}}, nil},
		{"a file a gate names", []Change{{Path: "docs/a.md", Op: Modified}}, []string{"spec:docs"}},
		{"git's own config", []Change{{Path: ".git/config", Op: Modified}}, nil},
	} {
		var got []string
		for _, d := range newWatch(Options{Spec: sp}, "").dueGates(c.cs) {
			got = append(got, d.ID)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestJudge_Evidence(t *testing.T) {
	src := []Change{{Path: "a.go", Op: Modified, seq: 3}}
	run := func(id string, exit int) GateRun { return GateRun{Gate: "spec:" + id, Ended: Ended{Exit: num(exit)}} }
	for _, c := range []struct {
		name string
		at   []string
		ev   []string
		r    reading
		want []says
	}{
		{"every entry green", []string{"done"}, []string{"unit", "kind:scan"}, reading{changes: src, gates: []GateRun{run("unit", 0), run("scan", 0)}},
			[]says{{"rule:proof", gad.Held, 9, "", false, gad.ByGate, ""}}},
		{"one red", []string{"done"}, []string{"unit", "kind:scan"}, reading{changes: src, gates: []GateRun{run("unit", 1), run("scan", 0)}},
			[]says{{"rule:proof", gad.Broken, 9, "unit", false, gad.ByGate, "exit 1"}}},
		{"red beside one not run", []string{"done"}, []string{"kind:scan", "unit"}, reading{changes: src, gates: []GateRun{run("unit", 1)}},
			[]says{{"rule:proof", gad.Broken, 9, "unit", false, gad.ByGate, "exit 1"}}},
		{"one not run", []string{"done"}, []string{"unit", "kind:scan"}, reading{changes: src, gates: []GateRun{run("unit", 0)}},
			[]says{{"rule:proof", gad.Unknown, 9, "kind:scan", false, gad.ByGate, "gate_not_run"}}},
		{"nothing changed that a gate counts", []string{"done"}, []string{"unit"}, reading{changes: []Change{{Path: "a.md", Op: Modified}}}, nil},
		{"another moment", []string{"push"}, []string{"unit"}, reading{changes: src, gates: []GateRun{run("unit", 1)}}, nil},
		{"no moment", nil, []string{"unit"}, reading{changes: src, gates: []GateRun{run("unit", 0)}},
			[]says{{"rule:proof", gad.Unknown, 9, "", false, gad.ByGate, "names_no_moment"}}},
		{"no evidence named", []string{"done"}, nil, reading{changes: src, gates: []GateRun{run("unit", 0)}},
			[]says{{"rule:proof", gad.Unknown, 9, "", false, gad.ByGate, "names_no_evidence"}}},
		{"a commit's gates are not run", []string{"commit"}, []string{"unit"}, reading{point: atCommit, changes: src},
			[]says{{"rule:proof", gad.Unknown, 9, "unit", false, gad.ByGate, "gate_not_run"}}},
	} {
		sp := compiled(declared("proof", spec.RequireEvidence, func(r *spec.Rule) { r.At, r.Evidence = c.at, c.ev }))
		sp.Gates = []spec.Declared{gateOf("unit", nil), gateOf("scan", func(g *spec.Gate) { g.Kind = "scan" })}
		c.r.by, c.r.stop = disk, 9
		if c.r.point == "" {
			c.r.point = atDone
		}
		got := slices.DeleteFunc(saying(newWatch(Options{Spec: sp}, "").judge(c.r)), func(s says) bool { return s.Row != "rule:proof" })
		if len(got) == 0 {
			got = nil
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
}
