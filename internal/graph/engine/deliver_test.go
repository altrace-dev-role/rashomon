package engine

import (
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
	"github.com/altrace-dev-role/rashomon/internal/steer/render"
)

// wideRecords is the store unit of unitRepo's shape with five lessons on
// its file, each with a title and a clause near the approved-text bound, so
// the five lines together pass the briefing cap and any three do not.
func wideRecords(t *testing.T) *graph.Store {
	t.Helper()
	g := synth(t, []synFile{{"store", "store/loader.py", []synSym{fn("load_rows")}}}, nil, nil)
	rev := graph.RevCommit(graphtest.Commit)
	words := strings.TrimSpace(strings.Repeat("the loader reads each row of the store once and closes it ", 3))[:150]
	for i := 1; i <= MaxLines; i++ {
		id := graph.ID("les:L" + strconv.Itoa(i))
		g.AssertNode(graph.Node{ID: id, Kind: "lesson", Tier: graph.Declared, Conf: 1, Rev: rev,
			Attrs: map[string]string{"title": "L" + strconv.Itoa(i) + " " + words, "clause": words, "source": "docs/" + string(id[4:]) + ".md"}})
		g.AssertEdge(graph.Edge{Src: id, Pred: graph.AppliesTo, Dst: graph.FileID("store/loader.py"), Tier: graph.Declared, Conf: 1, Rev: rev})
	}
	return g
}

// TestDeliver_ALinePastTheCapIsDroppedAsOverTheCap: the ladder steps down
// while the renderer refuses the note for its size alone, and each line it
// stepped past is dropped as over the cap. Five lines that bind and together
// pass the briefing cap: the brief keeps the first that fit and names each
// of the rest as over the cap.
func TestDeliver_ALinePastTheCapIsDroppedAsOverTheCap(t *testing.T) {
	b := UnitBrief(wideRecords(t), unitRev, storeUnit, Brief{}, Options{})
	if len(b.Lines) != MaxLines || b.Kept == 0 || b.Kept == len(b.Lines) {
		t.Fatalf("premise: %d lines, %d kept; want %d that bind and fewer that fit\n%s", len(b.Lines), b.Kept, MaxLines, b.Text())
	}
	if len(b.Text()) > render.MaxBriefingMessageBytes {
		t.Errorf("the brief is %d bytes, over the cap", len(b.Text()))
	}
	for i, l := range b.Lines {
		why := whyOf(b.Decisions, l.Key)
		if want := "dropped: over the brief's cap"; i >= b.Kept && why != want {
			t.Errorf("line %d (%s): %q, want %q", i+1, l.Key, why, want)
		}
		if i < b.Kept && why != "" {
			t.Errorf("line %d (%s) is kept and has the decision %q", i+1, l.Key, why)
		}
	}
}

// TestDeliver_ACheckRefusalIsNotReadAsTheCap: where the renderer refuses the
// note for anything but its size, the line's decision names that refusal and
// not the cap, so the evidence does not say the budget cut a brief a check
// stopped. The same five lines at a revision the slot refuses (it is no
// commit's hash): no step renders, the brief is empty, and every line's
// decision is the revision's refusal. Break: record every step past as over
// the cap, and a brief no shorter form could have delivered reads as too
// long.
func TestDeliver_ACheckRefusalIsNotReadAsTheCap(t *testing.T) {
	wide := UnitBrief(wideRecords(t), unitRev, storeUnit, Brief{}, Options{})
	b := Rebind(graph.RevCommit("not a revision"), wide.Lines)
	if !b.Empty() || len(b.Lines) != MaxLines {
		t.Fatalf("premise: %d lines, %d kept; want %d lines bound and none delivered", len(b.Lines), b.Kept, MaxLines)
	}
	for i, l := range b.Lines {
		why := whyOf(b.Decisions, l.Key)
		if !strings.HasPrefix(why, "refused: ") || !strings.Contains(why, "revision") || strings.Contains(why, "cap") {
			t.Errorf("line %d (%s): %q, want the revision's refusal", i+1, l.Key, why)
		}
	}
}

// TestLessons_ARecordNoLineNamesIsSkippedBeforeTheCut: the ablation arm
// matches every knowledge record and makes a line of the kinds the slot
// names. Five incidents and a lesson match the request alike and the
// incidents sort first: each is skipped by its kind and holds no place, so
// the lesson is the brief. Break: cut the matched rows at MaxLines before
// the kinds are read, and the lesson is cut, the slot refuses all five
// incidents, and the arm says nothing.
func TestLessons_ARecordNoLineNamesIsSkippedBeforeTheCut(t *testing.T) {
	g := synth(t, []synFile{{"store", "store/loader.py", []synSym{fn("load_rows")}}}, nil, nil)
	rev := graph.RevCommit(graphtest.Commit)
	row := func(id, kind string) {
		g.AssertNode(graph.Node{ID: graph.ID(id), Kind: kind, Tier: graph.Declared, Conf: 1, Rev: rev,
			Attrs: map[string]string{"title": "the loader closes each row", "clause": "the loader closes each row it reads"}})
	}
	for i := 1; i <= MaxLines; i++ {
		row("inc:I"+strconv.Itoa(i), "incident")
	}
	row("les:L1", "lesson")
	b := Build(g, rev, "why does the loader keep a row open", Options{Lessons: true})
	t.Logf("\n%s\nbrief:\n%s", b.Explain(), b.Text())
	if len(b.Rows) != MaxLines+1 {
		t.Fatalf("premise: %d rows matched, want the five incidents and the lesson", len(b.Rows))
	}
	if got := keysOf(b.Lines); len(got) != 1 || got[0] != "les:L1" || b.Kept != 1 {
		t.Errorf("lines %v, %d delivered; want the lesson alone, delivered", got, b.Kept)
	}
	for i := 1; i <= MaxLines; i++ {
		id := graph.ID("inc:I" + strconv.Itoa(i))
		if why := whyOf(b.Decisions, id); why != "skipped: incident" {
			t.Errorf("%s: %q, want it skipped by its kind", id, why)
		}
	}
	if len(b.Seeds) != 1 || b.Neighborhood != 1 {
		t.Errorf("%d seeds, neighborhood %d; want the one row that became a line", len(b.Seeds), b.Neighborhood)
	}
}
