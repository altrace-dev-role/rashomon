package engine

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

// The readers of these tests, by what each states of its records: "types"
// reads and proves every use and the contracts, "calls" proves calls and
// reads nothing else, "loose" reads calls it cannot prove and reads them
// again in an edited file, "again" is "calls" with that, "names" reads
// contracts and no call. "mute" states nothing. A possible call rests on
// every file of the language.
func impactUses() []lang.Uses {
	joints := graph.Carried{graph.Exposes, graph.Consumes, graph.Publishes, graph.Subscribes, graph.Reads, graph.Writes}
	whole := graph.Carried{graph.MayCall}
	return []lang.Uses{
		{Extractor: "types", Proves: true, Whole: whole, Carried: append(graph.Carried{graph.Calls, graph.MayCall, graph.References}, joints...)},
		{Extractor: "calls", Proves: true, Whole: whole, Carried: graph.Carried{graph.Calls, graph.MayCall}},
		{Extractor: "again", Proves: true, Whole: whole, Carried: graph.Carried{graph.Calls, graph.MayCall}, Edited: graph.Carried{graph.Calls}},
		{Extractor: "loose", Carried: graph.Carried{graph.Calls}, Edited: graph.Carried{graph.Calls}},
		{Extractor: "names", Carried: joints},
	}
}

// impactGraph is a graph built a file and an edge at a time.
type impactGraph struct {
	t   *testing.T
	s   *graph.Store
	rev graph.Rev
	h   graph.Header
}

func newImpactGraph(t *testing.T) *impactGraph {
	return &impactGraph{t: t, s: graph.NewStore(), rev: graph.RevCommit("c1")}
}

// file asserts a file read by extractor that declares funcs of the
// language "x", and returns the id of the first.
func (b *impactGraph) file(path, extractor string, funcs ...string) graph.ID {
	first := graph.ID("")
	b.s.AssertNode(graph.Node{ID: graph.FileID(path), Kind: "file", Tier: graph.Algorithmic, Conf: 1, Rev: b.rev,
		Prov: graph.Prov{Extractor: extractor}})
	for _, f := range funcs {
		id := b.sym(path, "x", "func", f)
		if first == "" {
			first = id
		}
	}
	return first
}

func (b *impactGraph) sym(path, of, kind, name string) graph.ID {
	id := graph.SymID(of, "app/core", kind, name)
	b.s.AssertNode(graph.Node{ID: id, Kind: "sym", Tier: graph.Algorithmic, Conf: 1, Rev: b.rev, Attrs: map[string]string{"symkind": kind}})
	b.s.AssertEdge(graph.Edge{Src: graph.FileID(path), Pred: graph.Declares, Dst: id, Tier: graph.Algorithmic, Conf: 1, Rev: b.rev})
	return id
}

func (b *impactGraph) edge(src graph.ID, pred graph.Pred, dst graph.ID, tier graph.Tier) {
	b.s.AssertEdge(graph.Edge{Src: src, Pred: pred, Dst: dst, Tier: tier, Conf: 1, Rev: b.rev})
}

func (b *impactGraph) node(id graph.ID, kind string) graph.ID {
	b.s.AssertNode(graph.Node{ID: id, Kind: kind, Tier: graph.Algorithmic, Conf: 0.7, Rev: b.rev})
	return id
}

func (b *impactGraph) impact(name string) Blast {
	b.t.Helper()
	return b.within(name, Bound{Depth: ReachDepth, Nodes: ReachNodes})
}

func (b *impactGraph) within(name string, bound Bound) Blast {
	b.t.Helper()
	got, err := Impact(b.s, b.h, b.rev, name, ImpactOptions{Bound: bound, Uses: impactUses()})
	if err != nil {
		b.t.Fatalf("Impact(%q): %v", name, err)
	}
	return got
}

// exact is a figure both of whose counts are the whole count.
func exact(proven, inclusive int) figure.Figure {
	return figure.Figure{Proven: proven, Inclusive: inclusive, ProvenKnown: true, InclusiveKnown: true}
}

// atLeast is exact with more that was not read.
func atLeast(proven, inclusive int) figure.Figure {
	f := exact(proven, inclusive)
	f.Truncated = true
	return f
}

func wantFigure(t *testing.T, what string, got, want figure.Figure) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

// wantTwoGaps checks that gaps is files for one cause twice: once for the
// calls, which are read a file at a time, and once for the possible ones,
// which rest on every file (PF-PL6).
func wantTwoGaps(t *testing.T, gaps []Gap, why Cause, files int) {
	t.Helper()
	ok := len(gaps) == 2 && gaps[0].Pred == graph.Calls && gaps[1].Pred == graph.MayCall
	for _, g := range gaps {
		ok = ok && g.Why == why && g.Files == files
	}
	if !ok {
		t.Errorf("Gaps = %+v, want the calls and the possible calls of %d, %q", gaps, files, why)
	}
}

func directIDs(b Blast) []graph.ID {
	var out []graph.ID
	for _, d := range b.Direct {
		out = append(out, d.ID)
	}
	return out
}

// TestImpact_TwoCountsOfEachFigure: a proven call is in both counts, a
// possible one in the second alone, an inferred one in neither, and a
// caller joined twice counts once, by the stronger.
func TestImpact_TwoCountsOfEachFigure(t *testing.T) {
	b := newImpactGraph(t)
	f := b.file("app/core/f.x", "types", "f")
	a := b.file("app/core/a.x", "types", "a")
	m := b.file("app/core/m.x", "types", "m")
	guess := b.file("app/core/g.x", "types", "guess")
	top := b.file("app/core/top.x", "types", "top")
	b.edge(a, graph.Calls, f, graph.Proven)
	b.edge(a, graph.MayCall, f, graph.Algorithmic)
	b.edge(m, graph.MayCall, f, graph.Algorithmic)
	b.edge(guess, graph.Calls, f, graph.Inferred)
	b.edge(f, graph.Calls, f, graph.Proven)
	b.edge(top, graph.Calls, a, graph.Proven)
	b.edge(f, graph.Calls, guess, graph.Proven)
	b.edge(f, graph.MayCall, top, graph.Algorithmic)

	got := b.impact("f")
	wantFigure(t, "FanIn", got.FanIn, exact(1, 2))
	wantFigure(t, "FanOut", got.FanOut, exact(1, 2))
	// top calls a, and f may call top: the walk goes round once.
	wantFigure(t, "Reach", got.Reach, exact(2, 3))
	if got.Target != f || got.Rev != b.rev || len(got.Gaps) != 0 {
		t.Errorf("Target %s Rev %s Gaps %v", got.Target, got.Rev, got.Gaps)
	}
	if ids := directIDs(got); !slices.Equal(ids, []graph.ID{a, m}) {
		t.Errorf("Direct = %v", ids)
	}
	if d := got.Direct[0]; !d.Proven || d.Pred != graph.Calls || d.File != "file:app/core/a.x" || d.Stale || d.Via != "" {
		t.Errorf("the caller joined twice = %+v", d)
	}
}

// TestImpact_AZeroIsKnownOnlyWhereEveryFileWasRead (PF-PL11): with no
// caller found, one file of the language whose calls no reader read makes
// the count unknown; with one found, it makes it at least that.
func TestImpact_AZeroIsKnownOnlyWhereEveryFileWasRead(t *testing.T) {
	for _, c := range []struct {
		name        string
		add         func(b *impactGraph)
		zero, found figure.Figure
		why         Cause
	}{
		{"every file read", func(*impactGraph) {}, exact(0, 0), exact(1, 1), ""},
		{"one read for its names", func(b *impactGraph) { b.file("app/core/z.x", "names", "z") }, figure.Figure{}, atLeast(1, 1), Unread},
		{"one whose reader states nothing", func(b *impactGraph) { b.file("app/core/z.x", "mute", "z") }, figure.Figure{}, atLeast(1, 1), Unread},
		{"one that declares nothing", func(b *impactGraph) { b.file("app/core/z.x", "names") }, figure.Figure{}, atLeast(1, 1), Unread},
		{"one refused", func(b *impactGraph) {
			b.h.Refused, b.h.RefusedFiles = 1, []graph.Refusal{{Path: "app/core/z.x", Reason: "no"}}
		}, figure.Figure{}, atLeast(1, 1), Refused},
		{"one refused and not named", func(b *impactGraph) { b.h.Refused = 1 }, figure.Figure{}, atLeast(1, 1), Refused},
		{"a file of another language", func(b *impactGraph) { b.file("web/z.y", "names"); b.sym("web/z.y", "y", "func", "z") },
			exact(0, 0), exact(1, 1), ""},
		{"a refused file of another language", func(b *impactGraph) {
			b.h.Refused, b.h.RefusedFiles = 1, []graph.Refusal{{Path: "web/z.y", Reason: "no"}}
		}, exact(0, 0), exact(1, 1), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newImpactGraph(t)
			f := b.file("app/core/f.x", "types", "f", "lonely")
			b.edge(b.file("app/core/a.x", "types", "a"), graph.Calls, f, graph.Proven)
			c.add(b)
			zero, found := b.impact("lonely"), b.impact("f")
			wantFigure(t, "FanIn of a function with no caller", zero.FanIn, c.zero)
			wantFigure(t, "Reach of it", zero.Reach, c.zero)
			wantFigure(t, "FanIn of one with a caller", found.FanIn, c.found)
			wantFigure(t, "Reach of it", found.Reach, c.found)
			if c.why != "" {
				wantTwoGaps(t, zero.Gaps, c.why, 1)
			} else if len(zero.Gaps) != 0 {
				t.Errorf("Gaps = %+v, want none", zero.Gaps)
			}
		})
	}
}

// TestImpact_ARefusedFileIsOneGap: a file read as it was before it changed
// has a node and is refused. It is one gap, by that cause, of the calls to
// the function it declares and of the calls that function makes.
func TestImpact_ARefusedFileIsOneGap(t *testing.T) {
	b := newImpactGraph(t)
	f := b.file("app/core/f.x", "types", "f")
	b.edge(b.file("app/core/a.x", "types", "a"), graph.Calls, f, graph.Proven)
	b.h.Refused, b.h.RefusedFiles = 1, []graph.Refusal{{Path: "app/core/f.x", Reason: "changed since"}}
	got := b.impact("f")
	wantFigure(t, "FanIn", got.FanIn, atLeast(1, 1))
	wantFigure(t, "FanOut", got.FanOut, figure.Figure{})
	if len(got.Gaps) != 1 || got.Gaps[0].Why != Refused || got.Gaps[0].Files != 1 {
		t.Errorf("Gaps = %+v, want the one file, refused", got.Gaps)
	}
}

// edit reads the file at path again, after an edit that leaves what it
// declares, by an extractor that carries carried, with recs beside that.
func (b *impactGraph) edit(path, extractor string, carried graph.Carried, recs ...graph.Record) {
	b.rev = graph.RevOverlay("c1", 1)
	file := graph.FileID(path)
	recs = append(recs, graph.Record{Node: &graph.Node{ID: file, Kind: "file", Conf: 0.8, Tier: graph.Algorithmic, Prov: graph.Prov{Extractor: extractor}}})
	for _, e := range b.s.Out(file, graph.RevCommit("c1"), graph.Declares) {
		n, _ := b.s.Node(e.Dst, graph.RevCommit("c1"))
		recs = append(recs, graph.Record{Node: &n}, graph.Record{Edge: &e})
	}
	b.s.ApplyOverlay(file, []byte("edited"), recs, b.rev, carried)
}

// TestImpact_AnEditedFile: a call the index read in a file edited since may
// be gone, so its caller is listed and not counted, and the count is at
// least what the other files hold. A reader that reads calls again in the
// edited file leaves nothing unread.
func TestImpact_AnEditedFile(t *testing.T) {
	t.Run("the calls are not read again", func(t *testing.T) {
		b := newImpactGraph(t)
		f := b.file("app/core/f.x", "calls", "f", "g")
		a := b.file("app/core/a.x", "calls", "a")
		other := b.file("app/core/o.x", "calls", "other")
		b.edge(a, graph.Calls, f, graph.Proven)
		b.edge(other, graph.Calls, f, graph.Proven)
		b.edge(a, graph.Calls, graph.SymID("x", "app/core", "func", "g"), graph.Proven)
		b.edit("app/core/a.x", "calls", graph.Carried{graph.Declares})
		got, only := b.impact("f"), b.impact("g")
		wantFigure(t, "FanIn with a caller elsewhere", got.FanIn, atLeast(1, 1))
		wantFigure(t, "FanIn with its one caller edited", only.FanIn, figure.Figure{})
		wantFigure(t, "FanOut of a function in the edited file", b.impact("a").FanOut, figure.Figure{})
		// Its proven calls stand. What it may call does not: the edited
		// file can hold a type that adds to it.
		wantFigure(t, "FanOut of one in another", b.impact("other").FanOut, figure.Figure{Proven: 1, ProvenKnown: true})
		if len(only.Direct) != 1 || only.Direct[0].ID != a || !only.Direct[0].Stale {
			t.Errorf("Direct = %+v, want the edited caller, stale", only.Direct)
		}
		wantTwoGaps(t, only.Gaps, Edited, 1)
		if !slices.Equal(only.Gaps[0].Named, []string{"app/core/a.x"}) {
			t.Errorf("Gaps = %+v, want a.x named", only.Gaps)
		}
	})
	t.Run("the calls are read again", func(t *testing.T) {
		b := newImpactGraph(t)
		f := b.file("app/core/f.x", "loose", "f", "g")
		a := b.file("app/core/a.x", "loose", "a")
		g := graph.SymID("x", "app/core", "func", "g")
		b.edge(a, graph.Calls, f, graph.Algorithmic)
		// The index refused the file, and the edit reads it.
		b.h.Refused, b.h.RefusedFiles = 1, []graph.Refusal{{Path: "app/core/a.x", Reason: "no"}}
		b.edit("app/core/a.x", "loose", graph.Carried{graph.Declares, graph.Calls},
			graph.Record{Edge: &graph.Edge{Src: a, Pred: graph.Calls, Dst: g, Tier: graph.Algorithmic, Conf: 0.7}})
		wantFigure(t, "FanIn of the function the edit calls", b.impact("g").FanIn, figure.Figure{Inclusive: 1, InclusiveKnown: true})
		wantFigure(t, "FanIn of the one it no longer calls", b.impact("f").FanIn, figure.Figure{InclusiveKnown: true})
	})
}

// TestImpact_APossibleCallRestsOnEveryFile (PF-PL6): a proven call stands
// while the file it is in does, and a possible one while every file of the
// language does. With one file of it changed, or never read, a count that
// takes in the possible calls is unknown where the proven one is whole; a
// possible call read before an edit is listed and not counted. Another
// language's edit changes neither.
func TestImpact_APossibleCallRestsOnEveryFile(t *testing.T) {
	provenOnly := figure.Figure{Proven: 1, ProvenKnown: true}
	for _, c := range []struct {
		name, reader string
		change       func(b *impactGraph)
		// The figures of a, which calls f and may call m, and of those two.
		out, called, possible figure.Figure
		stale                 bool
		why                   Cause
	}{
		{"nothing changed", "calls", func(*impactGraph) {}, exact(1, 2), exact(1, 1), exact(0, 1), false, ""},
		{"another file edited", "calls", func(b *impactGraph) { b.edit("app/core/z.x", "calls", graph.Carried{graph.Declares}) },
			provenOnly, atLeast(1, 1), figure.Figure{}, true, Edited},
		{"another file edited and its calls read again", "again", func(b *impactGraph) { b.edit("app/core/z.x", "again", graph.Carried{graph.Declares, graph.Calls}) },
			provenOnly, provenOnly, figure.Figure{ProvenKnown: true}, true, Edited},
		{"another file refused", "calls", func(b *impactGraph) {
			b.h.Refused, b.h.RefusedFiles = 1, []graph.Refusal{{Path: "app/core/z.x", Reason: "no"}}
		}, provenOnly, atLeast(1, 1), figure.Figure{Inclusive: 1, InclusiveKnown: true, Truncated: true}, false, Refused},
		{"a file of another language edited", "calls", func(b *impactGraph) { b.edit("web/z.y", "calls", graph.Carried{graph.Declares}) },
			exact(1, 2), exact(1, 1), exact(0, 1), false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newImpactGraph(t)
			f, m := b.file("app/core/f.x", c.reader, "f"), b.file("app/core/m.x", c.reader, "m")
			a := b.file("app/core/a.x", c.reader, "a")
			b.file("app/core/z.x", c.reader, "z")
			b.file("web/z.y", c.reader)
			b.sym("web/z.y", "y", "func", "z")
			b.edge(a, graph.Calls, f, graph.Proven)
			b.edge(a, graph.MayCall, m, graph.Algorithmic)
			c.change(b)
			from, called, possible := b.impact("a"), b.impact("f"), b.impact("m")
			wantFigure(t, "FanOut of the caller", from.FanOut, c.out)
			wantFigure(t, "FanIn of what it calls", called.FanIn, c.called)
			wantFigure(t, "FanIn of what it may call", possible.FanIn, c.possible)
			wantFigure(t, "Reach of what it calls", called.Reach, c.called)
			wantFigure(t, "Reach of what it may call", possible.Reach, c.possible)
			if len(called.Direct) != 1 || called.Direct[0].Stale {
				t.Errorf("the caller of what it calls = %+v, want it counted", called.Direct)
			}
			if len(possible.Direct) != 1 || possible.Direct[0].ID != a || possible.Direct[0].Stale != c.stale {
				t.Errorf("the caller of what it may call = %+v, want stale %v", possible.Direct, c.stale)
			}
			var named []Gap
			for _, g := range from.Gaps {
				if g.Pred == graph.MayCall {
					named = append(named, g)
				}
			}
			if c.why == "" && len(named) != 0 || c.why != "" && (len(named) != 1 || named[0].Why != c.why || !slices.Equal(named[0].Named, []string{"app/core/z.x"})) {
				t.Errorf("Gaps of the possible calls = %+v, want z.x, %q", from.Gaps, c.why)
			}
		})
	}
}

// TestImpact_AReaderThatProvesNothing: its proven count is unknown, never a
// 0, and its other count is known.
func TestImpact_AReaderThatProvesNothing(t *testing.T) {
	b := newImpactGraph(t)
	f := b.file("app/core/f.x", "loose", "f")
	b.edge(b.file("app/core/a.x", "loose", "a"), graph.Calls, f, graph.Algorithmic)
	got := b.impact("f")
	want := figure.Figure{Inclusive: 1, InclusiveKnown: true}
	wantFigure(t, "FanIn", got.FanIn, want)
	wantFigure(t, "Reach", got.Reach, want)
	wantFigure(t, "FanOut", got.FanOut, figure.Figure{InclusiveKnown: true})
}

// TestImpact_ATypeIsUsedWithoutACall: a type's uses are references, so a
// reader of calls alone does not make its zero known.
func TestImpact_ATypeIsUsedWithoutACall(t *testing.T) {
	for _, c := range []struct {
		reader      string
		zero, found figure.Figure
	}{{"types", exact(0, 0), exact(1, 1)}, {"calls", figure.Figure{}, atLeast(1, 1)}} {
		b := newImpactGraph(t)
		b.file("app/core/f.x", c.reader, "f")
		b.sym("app/core/f.x", "x", "type", "Unused")
		used := b.sym("app/core/f.x", "x", "type", "Used")
		b.edge(b.file("app/core/a.x", c.reader, "a"), graph.References, used, graph.Proven)
		wantFigure(t, c.reader+": FanIn of a type nobody names", b.impact("Unused").FanIn, c.zero)
		wantFigure(t, c.reader+": FanIn of one named once", b.impact("Used").FanIn, c.found)
	}
}

// TestImpact_ReachesThroughAContract: what depends on a route depends on
// the function that serves it, in this repository or another, one step
// away. The walk stops at the other repository, whose callers are in its
// own index, and says so; two callers of one route do not depend on each
// other.
func TestImpact_ReachesThroughAContract(t *testing.T) {
	const repo = "host.example/org/web"
	b := newImpactGraph(t)
	h := b.file("app/core/h.x", "types", "handler")
	c := b.file("app/core/c.x", "types", "client")
	route := b.node("contract:http:comp:core:GET:/items", "contract")
	far := b.node(graph.GlobalID(repo, "sym:y:web:func:load"), "foreign")
	b.edge(h, graph.Exposes, route, graph.Algorithmic)
	b.edge(c, graph.Consumes, route, graph.Algorithmic)
	b.edge(far, graph.Consumes, route, graph.Proven)
	got := b.impact("handler")
	wantFigure(t, "FanIn", got.FanIn, exact(0, 2))
	wantFigure(t, "Reach", got.Reach, atLeast(0, 2))
	if ids := directIDs(got); !slices.Equal(ids, []graph.ID{far, c}) || got.Direct[0].Via != route || got.Direct[0].Proven {
		t.Errorf("Direct = %+v", got.Direct)
	}
	if !slices.Equal(got.Repos, []string{repo}) {
		t.Errorf("Repos = %v", got.Repos)
	}
	wantFigure(t, "FanIn of a caller of the route", b.impact("client").FanIn, exact(0, 0))
	wantFigure(t, "FanIn of the route", b.impact("GET:/items").FanIn, figure.Figure{Inclusive: 3, InclusiveKnown: true})

	t.Run("a repository not read", func(t *testing.T) {
		b := newImpactGraph(t)
		b.edge(b.file("app/core/h.x", "types", "handler", "plain"), graph.Exposes, b.node("contract:http:comp:core:GET:/items", "contract"), graph.Algorithmic)
		b.h.LeftOut, b.h.LeftOutDirs = 2, []graph.LeftDir{{Path: "../web", Why: "it has no index"}, {Path: "env", Why: "an environment"}}
		got := b.impact("handler")
		wantFigure(t, "FanIn of the function behind the route", got.FanIn, figure.Figure{ProvenKnown: true})
		if len(got.Gaps) != 1 || got.Gaps[0].Why != Apart || !slices.Equal(got.Gaps[0].Named, []string{"../web"}) {
			t.Errorf("Gaps = %+v", got.Gaps)
		}
		wantFigure(t, "FanIn of one behind none", b.impact("plain").FanIn, exact(0, 0))
	})
	t.Run("a language whose contracts are not read", func(t *testing.T) {
		b := newImpactGraph(t)
		b.edge(b.file("app/core/h.x", "types", "handler"), graph.Exposes, b.node("contract:http:comp:core:GET:/items", "contract"), graph.Algorithmic)
		b.file("web/z.y", "calls")
		wantFigure(t, "FanIn", b.impact("handler").FanIn, figure.Figure{ProvenKnown: true})
	})
	t.Run("a route its file serves", func(t *testing.T) {
		b := newImpactGraph(t)
		h := b.file("app/core/h.x", "types", "handler")
		b.file("app/core/routes.x", "types")
		c := b.file("app/core/c.x", "types", "client")
		route := b.node("contract:http:comp:core:GET:/items", "contract")
		b.edge("file:app/core/routes.x", graph.References, h, graph.Proven)
		b.edge("file:app/core/routes.x", graph.Exposes, route, graph.Algorithmic)
		b.edge(c, graph.Consumes, route, graph.Algorithmic)
		got := b.impact("handler")
		wantFigure(t, "FanIn", got.FanIn, exact(1, 1))
		wantFigure(t, "Reach", got.Reach, exact(1, 2))
	})
}

// TestImpact_ATable: a change to a table reaches who reads it and who
// writes it; a change to a writer reaches the readers alone. No reader
// proves a use of a table or a contract, so that count is unknown.
func TestImpact_ATable(t *testing.T) {
	b := newImpactGraph(t)
	w := b.file("app/core/w.x", "types", "writer")
	w2 := b.file("app/core/w2.x", "types", "writer2")
	r := b.file("app/core/r.x", "types", "reader")
	table := b.node("tbl:public.items", "table")
	b.edge(w, graph.Writes, table, graph.Algorithmic)
	b.edge(w, graph.Reads, table, graph.Algorithmic)
	b.edge(w2, graph.Writes, table, graph.Algorithmic)
	b.edge(r, graph.Reads, table, graph.Algorithmic)
	got := b.impact("public.items")
	wantFigure(t, "FanIn of the table", got.FanIn, figure.Figure{Inclusive: 3, InclusiveKnown: true})
	wantFigure(t, "FanOut of the table", got.FanOut, figure.Figure{})
	if ids := directIDs(b.impact("writer")); !slices.Equal(ids, []graph.ID{r}) {
		t.Errorf("the writer's dependents = %v, want the reader alone", ids)
	}
}

// TestImpact_TheWalkIsBounded: a walk that stops with a caller left to
// visit says so, and one that ends on its bound with none left does not.
func TestImpact_TheWalkIsBounded(t *testing.T) {
	b := newImpactGraph(t)
	last := b.file("app/core/f0.x", "types", "f0")
	for i := 1; i <= 4; i++ {
		next := b.file(fmt.Sprintf("app/core/f%d.x", i), "types", fmt.Sprintf("f%d", i))
		b.edge(next, graph.Calls, last, graph.Proven)
		last = next
	}
	for _, c := range []struct {
		bound Bound
		want  figure.Figure
	}{
		{Bound{Depth: 3, Nodes: 200}, atLeast(3, 3)},
		{Bound{Depth: 4, Nodes: 200}, exact(4, 4)},
		{Bound{Depth: 9, Nodes: 4}, exact(4, 4)},
		{Bound{Depth: 9, Nodes: 2}, atLeast(2, 2)},
		{Bound{}, atLeast(0, 0)},
	} {
		wantFigure(t, fmt.Sprintf("Reach within %+v", c.bound), b.within("f0", c.bound).Reach, c.want)
	}
}

// TestImpact_ANameIsOneNodeOrRefused (PF-PL8): an id, a qualified name, or
// one after its unit's path; anything else is refused, naming what it may
// have meant.
func TestImpact_ANameIsOneNodeOrRefused(t *testing.T) {
	b := newImpactGraph(t)
	b.file("app/core/f.x", "types", "run")
	stop := b.sym("app/core/f.x", "x", "method", "Job.stop")
	b.file("lib/f.x", "types")
	other := graph.SymID("x", "lib", "func", "run")
	b.node(other, "sym")
	b.edge("file:lib/f.x", graph.Declares, other, graph.Algorithmic)
	run := graph.SymID("x", "app/core", "func", "run")
	b.node("tbl:public.items", "table")
	b.node("contract:http:?:GET:/items", "contract")
	for name, want := range map[string]graph.ID{
		string(run): run, "app/core.run": run, "core.run": run, "lib.run": other, "Job.stop": stop, "core.Job.stop": stop,
		"tbl:public.items": "tbl:public.items", "contract:http:?:GET:/items": "contract:http:?:GET:/items",
	} {
		if got := b.impact(name); got.Target != want {
			t.Errorf("Impact(%q) is of %s, want %s", name, got.Target, want)
		}
	}
	for name, near := range map[string][]graph.ID{
		"run": {run, other}, "stop": {stop}, "ore.run": {run, other}, "items": {"tbl:public.items"}, "nothing": nil, "": nil,
		"GET:/items": {"contract:http:?:GET:/items"}, "file:app/core/f.x": {run, stop}, "file:none.x": nil,
	} {
		_, err := Impact(b.s, b.h, b.rev, name, ImpactOptions{Uses: impactUses()})
		var refused *NameRefused
		if !errors.As(err, &refused) || !slices.Equal(refused.Near, near) || refused.More != 0 || refused.Name != name {
			t.Errorf("Impact(%q) = %v, want it refused naming %v", name, err, near)
		}
	}
	for i := range 12 {
		unit := fmt.Sprintf("many/u%02d", i)
		b.node(graph.SymID("x", unit, "func", "many"), "sym")
	}
	_, err := Impact(b.s, b.h, b.rev, "many", ImpactOptions{})
	var refused *NameRefused
	if !errors.As(err, &refused) || len(refused.Near) != maxNear || refused.More != 12-maxNear {
		t.Errorf("twelve of one name = %v", err)
	}
}
