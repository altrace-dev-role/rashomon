package engine

import (
	"slices"
	"strconv"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// whyOf is the reason Select gave for id, "" when it gave none.
func whyOf(ds []Decision, id graph.ID) string {
	for _, d := range ds {
		if d.ID == id {
			return d.Why
		}
	}
	return ""
}

// TestSelect_ASymbolOnlyItsUnitDeclaresJoinsNoLine: a line is keyed on a
// file. A symbol a unit declares and no file does (an interface's methods)
// has no file line to join, so it takes none and is skipped; one a unit and
// a file both declare joins the file's line, whichever edge is read first;
// and neither is given the unit as its file, for its line, its path role or
// a consumer's file. Break: key a symbol on its first Declares source, and
// the unit's id becomes a line whose path is no file.
func TestSelect_ASymbolOnlyItsUnitDeclaresJoinsNoLine(t *testing.T) {
	rev := graph.RevCommit("c1")
	s := graph.NewStore()
	unit, file := graph.UnitID("lx", "tests"), graph.FileID("store/store.lx")
	own := graph.SymID("lx", "tests", "method", "Reader.Read")
	both := graph.SymID("lx", "tests", "func", "store.Open")
	for id, kind := range map[graph.ID]string{unit: "unit", file: "file", own: "sym", both: "sym"} {
		s.AssertNode(graph.Node{ID: id, Kind: kind, Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	}
	for _, e := range [][2]graph.ID{{unit, own}, {unit, both}, {file, both}} {
		s.AssertEdge(graph.Edge{Src: e[0], Pred: graph.Declares, Dst: e[1], Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	}
	if got := declaring(s, rev, own); got != "" {
		t.Errorf("declaring(a symbol its unit alone declares) = %q, want none", got)
	}
	if got := declaring(s, rev, both); got != file {
		t.Errorf("declaring(a symbol a unit and a file declare) = %q, want %q", got, file)
	}
	if key, ok := lineKey(s, rev, Candidate{ID: own, Kind: "sym"}); ok || key != "" {
		t.Errorf("lineKey(a symbol its unit alone declares) = %q, %v; want none", key, ok)
	}
	// The unit's directory is a test directory and the file's is not, so a
	// symbol classed by the unit in its file's place would read as a test.
	if got := nodeRole(s, rev, both); got != roleProd {
		t.Errorf("nodeRole(a symbol the file declares) = %s, want the file's", got)
	}
	lines, decisions := Select(s, rev, []Candidate{{ID: own, Kind: "sym", Score: 0.9}, {ID: both, Kind: "sym", Score: 0.5}})
	if got := keysOf(lines); !slices.Equal(got, []graph.ID{file}) {
		t.Errorf("lines %v, want the file's alone", got)
	}
	if why := whyOf(decisions, own); why != "skipped: sym" {
		t.Errorf("the symbol no file declares: %q, want it skipped", why)
	}
	if why := whyOf(decisions, both); why != "selected" {
		t.Errorf("the symbol the file declares: %q, want it selected", why)
	}
}

// TestSelect_ARecordNoLineNamesHoldsNoPlace: the slot names a lesson, a
// decision and a requirement and refuses a line of any other knowledge kind,
// so such a record is given no line before the MaxLines cut. Five incidents
// score above a lesson and a file: the two that render are the lines, and
// each incident is skipped. Break: give every knowledge kind a line, and the
// five incidents are the five lines, the slot refuses each, and the brief
// says nothing.
func TestSelect_ARecordNoLineNamesHoldsNoPlace(t *testing.T) {
	rev := graph.RevCommit("c1")
	s := graph.NewStore()
	var cands []Candidate
	for i := 1; i <= MaxLines; i++ {
		cands = append(cands, Candidate{ID: graph.ID("inc:I" + strconv.Itoa(i)), Kind: "incident", Score: 0.9})
	}
	lesson, file := graph.ID("les:L1"), graph.FileID("store/store.lx")
	cands = append(cands, Candidate{ID: lesson, Kind: "lesson", Score: 0.2}, Candidate{ID: file, Kind: "file", Score: 0.1})
	lines, decisions := Select(s, rev, cands)
	if got := keysOf(lines); !slices.Equal(got, []graph.ID{lesson, file}) {
		t.Fatalf("lines %v, want the lesson and the file", got)
	}
	for _, c := range cands[:MaxLines] {
		if why := whyOf(decisions, c.ID); why != "skipped: incident" {
			t.Errorf("%s: %q, want it skipped by its kind", c.ID, why)
		}
	}
	for _, kind := range []string{"lesson", "decision", "requirement"} {
		if !lineKind(kind) || !IsKnowledge(kind) {
			t.Errorf("%s is a knowledge kind a line names", kind)
		}
	}
	for _, kind := range []string{"incident", "convention", "exception", "flow", "objective", "file", ""} {
		if lineKind(kind) {
			t.Errorf("a line names no %q", kind)
		}
	}
}

// TestSelect_ACutCandidateNamesItsGroupsRank: a candidate past the budget is
// cut with its group's place among all the groups, and one within it is
// selected with its line. Seven files in score order: five lines, and the
// sixth and seventh cut at ranks 6 and 7 of 7.
func TestSelect_ACutCandidateNamesItsGroupsRank(t *testing.T) {
	rev := graph.RevCommit("c1")
	s := graph.NewStore()
	var cands []Candidate
	for i := 1; i <= MaxLines+2; i++ {
		cands = append(cands, Candidate{ID: graph.FileID("pkg/f" + strconv.Itoa(i) + ".lx"), Kind: "file", Score: 1 - float64(i)/10})
	}
	lines, decisions := Select(s, rev, cands)
	if len(lines) != MaxLines || len(decisions) != len(cands) {
		t.Fatalf("%d lines, %d decisions; want %d and %d", len(lines), len(decisions), MaxLines, len(cands))
	}
	for i, d := range decisions {
		want := Decision{ID: cands[i].ID, Line: i + 1, Why: "selected"}
		if i >= MaxLines {
			want = Decision{ID: cands[i].ID, Why: "cut: budget (group rank " + strconv.Itoa(i+1) + " of 7)"}
		}
		if d != want {
			t.Errorf("decision %d = %+v, want %+v", i+1, d, want)
		}
	}
}
