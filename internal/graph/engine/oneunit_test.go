package engine

import (
	"slices"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/graph"
	"github.com/altrace-ai/rashomon/internal/graph/graphtest"
)

// An index of one unit (a repository with one manifest at its root): every
// file is in the unit ".", so the unit tells no caller from the code it
// calls, and it is never in doubt.

const feePrompt = "Edit src/billing.ts to change fee to 5%"

// shop is that repository: billing declares the fee, statement calls it, and
// each of tests, a test file, calls it too.
func shop(t *testing.T, tests ...string) *graph.Store {
	t.Helper()
	files := []synFile{
		{".", "src/billing.ts", []synSym{{"const", "FEE", ""}, fn("computeFee")}},
		{".", "src/statement.ts", []synSym{fn("renderStatement")}},
		{".", "src/other.ts", []synSym{fn("unrelated")}},
	}
	calls := [][2]string{{"src/statement.ts#renderStatement", "src/billing.ts#computeFee"}}
	for _, p := range tests {
		files = append(files, synFile{".", p, []synSym{fn("checksFee")}})
		calls = append(calls, [2]string{p + "#checksFee", "src/billing.ts#computeFee"})
	}
	return synth(t, files, calls, nil)
}

func briefOf(g *graph.Store, prompt string) Brief {
	return Build(g, graph.RevCommit(graphtest.Commit), prompt, Options{IDF: true})
}

func toldConsumers(b Brief) []string {
	var out []string
	for _, l := range strings.Split(b.Text(), "\n") {
		if strings.HasPrefix(l, "consumer ") {
			out = append(out, l)
		}
	}
	return out
}

// A request that names a file is told the production file that calls it, by
// file: not the test, not a file that uses nothing of it, not itself. The
// unit line claims no consumer, since every file is inside the unit. Break:
// compare units, and "." is never outside ".".
func TestOneUnit_ANamedFileIsToldItsCallers(t *testing.T) {
	b := briefOf(shop(t, "src/billing.test.ts"), feePrompt)
	if got, want := files(b.Roles.Consumers), []graph.ID{graph.FileID("src/statement.ts")}; !slices.Equal(got, want) {
		t.Fatalf("consumers %v, want %v\n%s", got, want, b.Explain())
	}
	if len(b.Roles.UnitConsumers) != 0 || strings.Contains(b.Text(), "consumed by") {
		t.Errorf("a unit is said to be consumed from inside itself: %v\n%s", b.Roles.UnitConsumers, b.Text())
	}
	if got := toldConsumers(b); len(got) != 1 || !strings.HasPrefix(got[0], "consumer 'src/statement.ts'") {
		t.Errorf("consumer lines %q in\n%s", got, b.Text())
	}
}

// A symbol the request names is told its own callers and not the callers of
// the rest of its file; one nothing calls falls back to the file's.
func TestOneUnit_ANamedSymbolIsToldItsOwnCallers(t *testing.T) {
	g := synth(t, []synFile{
		{".", "src/billing.ts", []synSym{fn("computeFee"), fn("roundCents"), fn("idleHelper")}},
		{".", "src/statement.ts", []synSym{fn("renderStatement")}},
		{".", "src/ledger.ts", []synSym{fn("postEntry")}},
	}, [][2]string{
		{"src/statement.ts#renderStatement", "src/billing.ts#computeFee"},
		{"src/ledger.ts#postEntry", "src/billing.ts#roundCents"},
	}, nil)
	statement, ledger := graph.FileID("src/statement.ts"), graph.FileID("src/ledger.ts")
	for _, c := range []struct {
		prompt string
		want   []graph.ID
	}{
		{"Fix computeFee so it rounds up", []graph.ID{statement}},
		{"Fix roundCents so it rounds up", []graph.ID{ledger}},
		{"Fix idleHelper so it rounds up", []graph.ID{ledger, statement}},
	} {
		got := files(briefOf(g, c.prompt).Roles.Consumers)
		slices.Sort(got)
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: consumers %v, want %v", c.prompt, got, c.want)
		}
	}
}

// A file whose own symbols call each other is no caller of itself.
func TestOneUnit_AFileThatCallsItselfIsNoCaller(t *testing.T) {
	g := synth(t, []synFile{
		{".", "src/billing.ts", []synSym{fn("computeFee"), fn("roundCents")}},
	}, [][2]string{{"src/billing.ts#computeFee", "src/billing.ts#roundCents"}}, nil)
	if got := files(briefOf(g, feePrompt).Roles.Consumers); len(got) != 0 {
		t.Errorf("consumers %v, want none", got)
	}
}

// A file that only imports the target is a caller by file: the import ends
// at the module the file declares.
func TestOneUnit_AnImportOfTheFileIsACaller(t *testing.T) {
	g := shop(t)
	rev := graph.RevCommit(graphtest.Commit)
	mod := graph.SymID(synLang, ".", "mod", "src/billing")
	g.AssertNode(graph.Node{ID: mod, Kind: "mod", Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	for _, e := range []graph.Edge{
		{Src: graph.FileID("src/billing.ts"), Pred: graph.Declares, Dst: mod},
		{Src: graph.FileID("src/other.ts"), Pred: graph.Imports, Dst: mod},
	} {
		e.Tier, e.Conf, e.Rev = graph.Algorithmic, 1, rev
		g.AssertEdge(e)
	}
	if got := files(briefOf(g, feePrompt).Roles.Consumers); !slices.Contains(got, graph.FileID("src/other.ts")) {
		t.Errorf("consumers %v lack the file that imports billing", got)
	}
}

// At a second unit the rule is the unit's again: a caller in the target's own
// unit is no consumer, and the one outside it is.
func TestOneUnit_ASecondUnitRestoresTheUnitBoundary(t *testing.T) {
	g := synth(t, []synFile{
		{"billing", "billing/fee.ts", []synSym{fn("computeFee")}},
		{"billing", "billing/inner.ts", []synSym{fn("sumFees")}},
		{"report", "report/page.ts", []synSym{fn("renderPage")}},
	}, [][2]string{
		{"billing/inner.ts#sumFees", "billing/fee.ts#computeFee"},
		{"report/page.ts#renderPage", "billing/fee.ts#computeFee"},
	}, nil)
	b := briefOf(g, "Edit billing/fee.ts to change the fee")
	if got, want := files(b.Roles.Consumers), []graph.ID{graph.FileID("report/page.ts")}; !slices.Equal(got, want) || b.Roles.OneUnit {
		t.Errorf("consumers %v (one unit %v), want %v", got, b.Roles.OneUnit, want)
	}
}

// A vague request resolves to nothing the brief may state, so it is sent
// nothing: zero bytes, and no not-known line in what was decided either.
func TestOneUnit_AVagueRequestIsSentNothing(t *testing.T) {
	b := briefOf(shop(t), "Refactor our fee math to use 5 percent")
	if b.Text() != "" || !b.Empty() {
		t.Errorf("a vague request was sent %d bytes:\n%s", len(b.Text()), b.Text())
	}
	if slices.ContainsFunc(b.Lines, func(l Line) bool { return l.Role == RoleNotKnown }) {
		t.Errorf("a not-known line over an index of one unit: %+v", b.Lines)
	}
}

// Where related lines are left, they are sent with no not-known line above
// them in an index of one unit, and with it in an index of two: the unit
// withheld is in doubt only there.
func TestOneUnit_RelatedLinesCarryNoNotKnownLine(t *testing.T) {
	lines := []Line{{Key: "unit:ts:.", Role: RoleUnit}, {Key: "file:src/billing.ts", Role: RoleTarget}, {Key: "file:src/a.ts"}}
	none := func(string, string) string { return BandWithheld }
	for _, c := range []struct {
		name string
		r    Roles
		in   []Line
	}{
		{"a unit withheld", Roles{Unit: "unit:ts:.", Basis: BasisCoverage}, lines},
		{"no unit claimed", Roles{}, lines[2:]},
	} {
		for _, one := range []bool{true, false} {
			c.r.OneUnit = one
			kept, _ := withhold(slices.Clone(c.in), nil, c.r, none)
			if got := kept[0].Role == RoleNotKnown; got == one || kept[len(kept)-1].Key != "file:src/a.ts" {
				t.Errorf("%s, one unit %v: kept %+v", c.name, one, kept)
			}
		}
	}
}
