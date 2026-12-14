package hook

// PL7 (PRD PF-PL7): the callers figure of a symbol in the repository graph,
// read from the index file the callers pass reads, on the specimen's shapes
// module. The Python reader writes ALGORITHMIC edges and no PROVEN calls fact,
// so the proven count of every figure here is unknown, never a 0.

import (
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// pl7Index is the repository graph's index file under the fixture's root.
func pl7Index(fix *pyFix) string {
	return filepath.Join(fix.root, filepath.FromSlash(graph.GraphFile))
}

// wantCallersFigure reports a figure that is not the one wanted.
func wantCallersFigure(t *testing.T, label string, got, want figure.Figure) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %+v, want %+v", label, got, want)
	}
}

// TestPL7_ACallersFigureCountsTheIndexsCallersAndStatesNoProven: Box.report is
// the one function that calls Box.area in the specimen's index, so the figure
// is one inclusive caller, known because the index was read. The index holds
// no PROVEN calls fact, so the proven count is unknown by construction: its
// flag is clear, and its count is 0 and never a known 0. Break: set the proven
// flag, leave the inclusive flag clear after a read, or count nothing, and
// this fails.
func TestPL7_ACallersFigureCountsTheIndexsCallersAndStatesNoProven(t *testing.T) {
	fix := newPyFix(t, nil, nil)
	fix.index(nil)
	area, report := authSym("method", "auth.shapes.Box.area"), authSym("method", "auth.shapes.Box.report")
	fix.fixtureCallers(area, report)
	got, err := CallersFigure(pl7Index(fix), area, graph.FileID(shapesRel))
	if err != nil {
		t.Fatalf("CallersFigure(Box.area) = error %v, want a figure", err)
	}
	wantCallersFigure(t, "Box.area: callers figure", got, figure.Figure{Inclusive: 1, InclusiveKnown: true})
}

// TestPL7_ACallersFigureCountsEveryDistinctCaller: Box.area has Box.report and
// two callers no file holds, three distinct functions, so the figure says
// three and not a yes. Break: report whether any caller exists in place of how
// many, and this fails.
func TestPL7_ACallersFigureCountsEveryDistinctCaller(t *testing.T) {
	fix := newPyFix(t, nil, nil)
	area, report := authSym("method", "auth.shapes.Box.area"), authSym("method", "auth.shapes.Box.report")
	fix.index(nil, syntheticCall(syntheticCaller(1), area), syntheticCall(syntheticCaller(2), area))
	fix.fixtureCallers(area, report, syntheticCaller(1), syntheticCaller(2))
	got, err := CallersFigure(pl7Index(fix), area, graph.FileID(shapesRel))
	if err != nil {
		t.Fatalf("CallersFigure(Box.area) = error %v, want a figure", err)
	}
	wantCallersFigure(t, "Box.area with three callers: callers figure", got, figure.Figure{Inclusive: 3, InclusiveKnown: true})
}

// TestPL7_AFunctionNobodyCallsReadsAKnownZero: Box.report has a node in the
// index and no caller. The read was made and found none, so the inclusive
// count is a known 0, which is a different fact from an unknown one. Break:
// leave the inclusive flag clear where the count is 0, or return an error for
// a function with no caller, and this fails.
func TestPL7_AFunctionNobodyCallsReadsAKnownZero(t *testing.T) {
	fix := newPyFix(t, nil, nil)
	fix.index(nil)
	report := authSym("method", "auth.shapes.Box.report")
	fix.fixtureCallers(report)
	got, err := CallersFigure(pl7Index(fix), report, graph.FileID(shapesRel))
	if err != nil {
		t.Fatalf("CallersFigure(Box.report) = error %v, want a figure", err)
	}
	wantCallersFigure(t, "Box.report: callers figure", got, figure.Figure{InclusiveKnown: true})
}

// TestPL7_AnIndexThatCannotBeReadStatesNothing: a path with no file under it
// is an error and the zero figure, both counts unknown. Break: return a
// counted figure beside the error, or no error, and this fails.
func TestPL7_AnIndexThatCannotBeReadStatesNothing(t *testing.T) {
	fix := newPyFix(t, nil, nil)
	fix.index(nil)
	area := authSym("method", "auth.shapes.Box.area")
	got, err := CallersFigure(filepath.Join(fix.root, "no-such-index"), area, graph.FileID(shapesRel))
	if err == nil {
		t.Error("CallersFigure over a missing index: error = nil, want an error")
	}
	wantCallersFigure(t, "a missing index: callers figure", got, figure.Figure{})
}
