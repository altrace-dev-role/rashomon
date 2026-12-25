package platform

// PL7 (PRD PF-PL7): the figures of a name on the dispatch fixture. The log
// here is written by hand from the fixture's source and truth labels
// (pgraph/testdata/dispatch), not by pgraph: it is a hypothesis about what
// pgraph writes for that module, held by the rows below and by nothing else.
// Its may-call rows are the labels' truth, which an extractor may widen.

import (
	"context"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
)

const dispatchModule = "example.test/dispatch"

// dispatchRows is the dispatch module's log, a row to a record: subject,
// predicate, object and tier, each id spelled after the module path.
const dispatchRows = `
pkg:app declares func:app.Total PROVEN
pkg:app declares func:app.RunAll PROVEN
pkg:shape declares type:shape.Circle PROVEN
type:shape.Circle declares method:shape.Circle.Area PROVEN
pkg:extra declares type:extra.Rect PROVEN
type:extra.Rect declares method:extra.Rect.seal PROVEN
func:app.RunAll calls func:app.Total PROVEN
func:app.RunAll calls func:app.Label PROVEN
func:app.RunAll calls func:app.Closure PROVEN
func:app.RunAll calls func:app.UseHolder PROVEN
func:app.RunAll calls func:app.Vol PROVEN
func:app.RunAll calls func:shape.Seal PROVEN
func:app.RunAll calls func:app.Fail PROVEN
func:app.Total calls method:shape.Shape.Area PROVEN
func:app.Closure calls method:shape.Shape.Area PROVEN
func:app.UseHolder calls method:shape.Shape.Area PROVEN
func:app.Vol calls method:shape.Shape.Area PROVEN
func:app.Vol calls method:shape.Solid.Volume PROVEN
func:app.Label calls method:shape.Namer.Name PROVEN
func:shape.Seal calls method:shape.sealed.seal PROVEN
pkg:app calls method:shape.Shape.Area PROVEN
func:app.Total may-call method:shape.Circle.Area ALGORITHMIC
func:app.Total may-call method:shape.Square.Area ALGORITHMIC
func:app.Total may-call method:shape.Tri.Area ALGORITHMIC
func:app.Label may-call method:shape.Circle.Name ALGORITHMIC
func:app.Label may-call method:shape.Base.Name ALGORITHMIC
func:app.Closure may-call method:shape.Circle.Area ALGORITHMIC
func:app.UseHolder may-call method:shape.Circle.Area ALGORITHMIC
func:app.Vol may-call method:shape.Cube.Area ALGORITHMIC
func:app.Vol may-call method:shape.Circle.Area ALGORITHMIC
func:app.Vol may-call method:shape.Cube.Volume ALGORITHMIC
func:app.Vol may-call method:app.Holder.Volume ALGORITHMIC
func:shape.Seal may-call method:shape.Circle.seal ALGORITHMIC
func:app.Fail may-call method:shape.Bad.Error ALGORITHMIC
pkg:app may-call method:shape.Circle.Area ALGORITHMIC
`

// bothRows is a small module on the same packages. Both calls Dup with a
// PROVEN fact and may call it. Only may call it. Weak calls it with an
// ALGORITHMIC fact: pgraph writes no such row, so the row holds the ruled
// reading that the tier, not the predicate, is the axis, and the shape the
// Python producer's edges have. Guess, Hunch and Doubt state it with the
// model-proposed tier, one calls fact and two may-call facts, and are in
// neither count. There are two may-call rows so that counting every may-call
// fact whatever its tier does not total the right answer by coincidence.
const bothRows = `
pkg:shape declares func:shape.Dup PROVEN
func:app.Both calls func:shape.Dup PROVEN
func:app.Both may-call func:shape.Dup ALGORITHMIC
func:app.Only may-call func:shape.Dup ALGORITHMIC
func:app.Weak calls func:shape.Dup ALGORITHMIC
func:app.Guess calls func:shape.Dup model-proposed
func:app.Hunch may-call func:shape.Dup model-proposed
func:app.Doubt may-call func:shape.Dup model-proposed
`

// dispatchSources is each package's one file as the sync read it.
var dispatchSources = map[string]string{
	"app/app.go":     "package app\n",
	"extra/extra.go": "package extra\n",
	"shape/shape.go": "package shape\n",
}

// dispatchLog is the log text of rows.
func dispatchLog(t *testing.T, rows string) string {
	t.Helper()
	spell := func(id string) string {
		kind, rest, _ := strings.Cut(id, ":")
		return kind + ":" + dispatchModule + "/" + rest
	}
	text := LogHeader + "\n"
	for _, row := range strings.Split(strings.TrimSpace(rows), "\n") {
		field := strings.Fields(row)
		if len(field) != 4 {
			t.Fatalf("fixture: row %q has %d fields, want 4", row, len(field))
		}
		text += "+\t" + spell(field[0]) + "\t" + field[1] + "\t" + spell(field[2]) + "\t" + field[3] + "\t" + cfg + "\tc1\t" + writerOf(field[3]) + "\n"
	}
	return text
}

// dispatchSynced is the module as a sync leaves it: the sources, the log of
// rows, their digests and the walk file that vouches for the pair.
func dispatchSynced(t *testing.T, rows string) string {
	t.Helper()
	root := t.TempDir()
	text := dispatchLog(t, rows)
	sidecar := DigestsHeader + "\n"
	put(t, filepath.Join(root, "go.mod"), []byte("module "+dispatchModule+"\n\ngo 1.25\n"))
	for _, rel := range slices.Sorted(maps.Keys(dispatchSources)) {
		put(t, filepath.Join(root, filepath.FromSlash(rel)), []byte(dispatchSources[rel]))
		sidecar += dispatchModule + "/" + path.Dir(rel) + "\t" + rel + "\t" + sumOf(dispatchSources[rel]) + "\n"
	}
	put(t, LogPath(root), []byte(text))
	put(t, digestsPath(root), []byte(sidecar))
	putWalk(t, root, sumOf(text), sumOf(sidecar))
	return root
}

// figuresFor is the one entry of an answer for name, and stops the test where
// the answer holds none or several.
func figuresFor(t *testing.T, got []NameFigures, name string) NameFigures {
	t.Helper()
	var found []NameFigures
	for _, entry := range got {
		if entry.Name == name {
			found = append(found, entry)
		}
	}
	if len(found) != 1 {
		t.Fatalf("Figures gave %d entries for %s, want 1: %+v", len(found), name, got)
	}
	return found[0]
}

// readFigure is the figure of a read that was made and not cut: both counts
// known.
func readFigure(proven, inclusive int) figure.Figure {
	return figure.Figure{Proven: proven, Inclusive: inclusive, ProvenKnown: true, InclusiveKnown: true}
}

// wantFigure reports a figure that is not the one wanted.
func wantFigure(t *testing.T, label string, got, want figure.Figure) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %+v, want %+v", label, got, want)
	}
}

// TestPL7_FanInIsTheOraclesTwoIntegersOnTheDispatchLog: a name's fan-in is
// the two integers the frozen A4 oracle reads from the same log. Circle.Area
// is called only through the interface: no PROVEN caller and five possible
// ones, the differ shape. Total has one PROVEN caller and no other, the
// proven-only shape. Rect.seal, spelled like shape's unexported method in
// another package, has none, the none shape. Each is known, and a fan-in is
// never cut. Break: count a may-call subject as PROVEN, or leave may-call
// subjects out of the inclusive count, or read the calls a symbol makes in
// place of the calls it receives, and this fails.
func TestPL7_FanInIsTheOraclesTwoIntegersOnTheDispatchLog(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	for _, tc := range []struct {
		name string
		dir  string
		want figure.Figure
	}{
		{"Circle.Area", "shape", readFigure(0, 5)},
		{"Total", "app", readFigure(1, 1)},
		{"Rect.seal", "extra", readFigure(0, 0)},
	} {
		entry := figuresFor(t, Figures(context.Background(), root, []string{tc.name}, DefaultBound), tc.name)
		if entry.Dir != tc.dir {
			t.Errorf("%s: Dir = %q, want %q", tc.name, entry.Dir, tc.dir)
		}
		wantFigure(t, tc.name+": fan-in", entry.FanIn, tc.want)
	}
}

// TestPL7_ACallerOfBothKindsCountsOnce: the tier is the axis. Dup has one
// proven caller, Both, and three inclusive ones: Both, which calls it and may
// call it and counts once, Only, which may call it, and Weak, which calls it
// with an ALGORITHMIC fact. Guess, Hunch and Doubt state it with the
// model-proposed tier and are in neither count. Break: add the two counts in
// place of taking their union (reads 4), leave an ALGORITHMIC calls fact out
// (reads 2), count a model-proposed calls fact (4), count every may-call fact
// whatever its tier (4), or count every model-proposed fact (6), and this
// fails.
func TestPL7_ACallerOfBothKindsCountsOnce(t *testing.T) {
	root := dispatchSynced(t, bothRows)
	entry := figuresFor(t, Figures(context.Background(), root, []string{"Dup"}, DefaultBound), "Dup")
	wantFigure(t, "Dup: fan-in", entry.FanIn, readFigure(1, 3))
}

// TestPL7_AStaleCallerPackageReadsUnknownNeverZero: a package edited since
// the sync clears the known flag of every figure that rests on it. The
// callers of Circle.Area are in app, Total's own calls are in app, and the
// walk from Circle.Area finds callers in app: all three read as the zero
// figure, unknown, not a count of 0. Rect.seal rests on extra alone and is
// still known. Break: check the declaring package alone, or return the count
// with the flag set, and this fails.
func TestPL7_AStaleCallerPackageReadsUnknownNeverZero(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	put(t, filepath.Join(root, "app", "app.go"), []byte("package app\n\nfunc Total() {}\n"))
	ctx := context.Background()
	area := figuresFor(t, Figures(ctx, root, []string{"Circle.Area"}, DefaultBound), "Circle.Area")
	wantFigure(t, "Circle.Area: fan-in after an edit to app", area.FanIn, figure.Figure{})
	wantFigure(t, "Circle.Area: reach after an edit to app", area.Reach, figure.Figure{})
	total := figuresFor(t, Figures(ctx, root, []string{"Total"}, DefaultBound), "Total")
	wantFigure(t, "Total: fan-out after an edit to app", total.FanOut, figure.Figure{})
	seal := figuresFor(t, Figures(ctx, root, []string{"Rect.seal"}, DefaultBound), "Rect.seal")
	wantFigure(t, "Rect.seal: fan-in after an edit to app", seal.FanIn, readFigure(0, 0))
	wantFigure(t, "Rect.seal: fan-out after an edit to app", seal.FanOut, readFigure(0, 0))
	wantFigure(t, "Rect.seal: reach after an edit to app", seal.Reach, readFigure(0, 0))
}

// TestPL7_AWalkCutByABoundSaysSo: the reach from Circle.Area finds its five
// callers and then RunAll, which calls four of them, six in all and none
// proven. A depth of 1 stops after the five with RunAll left to visit, and
// three nodes stop after three with two left: both are Truncated, with the
// count the walk reached. Total's one proven caller is a walk that ends by
// itself inside the default bound. Break: never set Truncated, or set it
// where the walk ended on its own, or count past Nodes, and this fails.
func TestPL7_AWalkCutByABoundSaysSo(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	for _, tc := range []struct {
		label string
		name  string
		bound Bound
		want  figure.Figure
	}{
		{"within the default bound", "Circle.Area", DefaultBound, readFigure(0, 6)},
		{"cut by depth", "Circle.Area", Bound{Depth: 1, Nodes: 200}, figure.Figure{Proven: 0, Inclusive: 5, ProvenKnown: true, InclusiveKnown: true, Truncated: true}},
		{"cut by nodes", "Circle.Area", Bound{Depth: 3, Nodes: 3}, figure.Figure{Proven: 0, Inclusive: 3, ProvenKnown: true, InclusiveKnown: true, Truncated: true}},
		{"a proven chain within the default bound", "Total", DefaultBound, readFigure(1, 1)},
	} {
		entry := figuresFor(t, Figures(context.Background(), root, []string{tc.name}, tc.bound), tc.name)
		wantFigure(t, tc.name+": reach "+tc.label, entry.Reach, tc.want)
	}
}

// TestPL7_FanOutIsTheSameReadTheOtherWay: the calls a symbol makes, proven
// and inclusive. Total calls Shape.Area with a PROVEN fact and may call three
// methods, so one and four. RunAll calls seven functions directly and may
// call none, so seven and seven. Break: swap subject and object, so fan-out
// reads the callers, and this fails.
func TestPL7_FanOutIsTheSameReadTheOtherWay(t *testing.T) {
	root := dispatchSynced(t, dispatchRows)
	for _, tc := range []struct {
		name string
		want figure.Figure
	}{
		{"Total", readFigure(1, 4)},
		{"RunAll", readFigure(7, 7)},
	} {
		entry := figuresFor(t, Figures(context.Background(), root, []string{tc.name}, DefaultBound), tc.name)
		wantFigure(t, tc.name+": fan-out", entry.FanOut, tc.want)
	}
}
