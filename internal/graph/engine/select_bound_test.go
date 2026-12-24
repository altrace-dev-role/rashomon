package engine

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// hubCands is a store of one table that readers symbols read, each declared
// by a file of its own, and the candidates of a neighborhood of it: the
// table first, the symbols in falling score, and lessons records that apply
// to the first symbol.
func hubCands(readers, lessons int) (*graph.Store, graph.Rev, []Candidate) {
	rev := graph.RevCommit("c1")
	s := graph.NewStore()
	node := func(id graph.ID, kind string) graph.ID {
		s.AssertNode(graph.Node{ID: id, Kind: kind, Tier: graph.Algorithmic, Conf: 1, Rev: rev})
		return id
	}
	edge := func(src graph.ID, pred graph.Pred, dst graph.ID) {
		s.AssertEdge(graph.Edge{Src: src, Pred: pred, Dst: dst, Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	}
	table := node(graph.TableID("public.jobs"), "table")
	cands := []Candidate{{ID: table, Kind: "table", Score: 0.9}}
	for i := range readers {
		file := node(graph.FileID(fmt.Sprintf("jobs/j%05d.lx", i)), "file")
		sym := node(graph.SymID("lx", "jobs", "func", fmt.Sprintf("j%05d.run", i)), "sym")
		edge(file, graph.Declares, sym)
		edge(sym, graph.Reads, table)
		cands = append(cands, Candidate{ID: sym, Kind: "sym", Score: 0.5 - float64(i)/1e6})
	}
	for i := range lessons {
		id := graph.ID(fmt.Sprintf("les:L%04d", i))
		cands[1].Knowledge = append(cands[1].Knowledge, id)
		cands = append(cands, Candidate{ID: id, Kind: "lesson", Score: 0.1})
	}
	return s, rev, cands
}

// TestW7C_M4_SelectReadsAHubInItsOwnSize: a table every job reads puts a
// candidate for each reader in the neighborhood, 65,536 of them at most
// (MaxNeighborhood), and Select still held two products of that: every
// record searched all the candidates for the ones it is on, and every reader
// of a table line searched all the lines for its own. Twenty thousand
// readers and five thousand lessons were seconds on the prompt's hook. Both
// are read once now, and the lines are the ones the searches found: the
// table's place goes to the best reader's line past the budget, and a lesson
// is scored and anchored as the line it applies to. Break: search cands for
// each record, or out for each reader, and the read is past its time.
func TestW7C_M4_SelectReadsAHubInItsOwnSize(t *testing.T) {
	const readers, lessons, part = 20000, 5000, 8
	var lines []Line
	var decisions []Decision
	var cands []Candidate
	took := func(readers, lessons int) time.Duration {
		var s *graph.Store
		var rev graph.Rev
		s, rev, cands = hubCands(readers, lessons)
		best := time.Hour
		for range 5 {
			start := time.Now()
			lines, decisions = Select(s, rev, cands)
			best = min(best, time.Since(start))
		}
		return best
	}
	small, big := took(readers/part, lessons/part), took(readers, lessons)
	file := func(i int) graph.ID { return graph.FileID(fmt.Sprintf("jobs/j%05d.lx", i)) }
	// The table led, then the first reader's file and the lessons on it at
	// its score; the table's place goes to the second reader's file, the
	// best line past the five.
	want := []graph.ID{file(1), file(0), "les:L0000", "les:L0001", "les:L0002"}
	if got := keysOf(lines); !slices.Equal(got, want) {
		t.Fatalf("lines %v; want %v", got, want)
	}
	if l := lines[2]; l.Anchor != file(0) || l.Score != 0.5 {
		t.Errorf("the lesson's line: anchor %q at %v; want the line it applies to, %q at 0.5", l.Anchor, l.Score, file(0))
	}
	groups := 1 + readers + lessons
	if got, want := whyOf(decisions, cands[0].ID), fmt.Sprintf("cut: budget (group rank %d of %d)", groups, groups); got != want {
		t.Errorf("the table: %q; want %q, its place given to a reader's line", got, want)
	}
	t.Logf("Select of %d candidates: %v at best of 5, and %v for 1/%d of them", len(cands), big, small, part)
}
