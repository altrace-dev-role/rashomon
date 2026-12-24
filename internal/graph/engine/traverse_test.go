package engine

import (
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestTraverse_ShortestDistanceBothWaysToDepth (W-DEBT.6): a seed is at
// distance zero, a node reached twice keeps its shortest distance, edges
// are walked in both directions, and nothing past the depth is reached.
func TestTraverse_ShortestDistanceBothWaysToDepth(t *testing.T) {
	rev := graph.RevCommit("c1")
	s := graph.NewStore()
	const a, b, c, d = graph.ID("sym:py:.:func:m.a"), graph.ID("sym:py:.:func:m.b"), graph.ID("sym:py:.:func:m.c"), graph.ID("sym:py:.:func:m.d")
	for _, id := range []graph.ID{a, b, c, d} {
		s.AssertNode(graph.Node{ID: id, Kind: "sym", Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	}
	for _, e := range [][2]graph.ID{{a, b}, {b, c}, {a, c}, {c, d}} {
		s.AssertEdge(graph.Edge{Src: e[0], Pred: graph.Calls, Dst: e[1], Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	}
	got := Traverse(s, []graph.ID{a}, 2, rev).Distance
	if want := map[graph.ID]int{a: 0, b: 1, c: 1, d: 2}; !reflect.DeepEqual(got, want) {
		t.Errorf("from a at depth 2: %v; want %v (c once at its shortest, d past c)", got, want)
	}
	got = Traverse(s, []graph.ID{a}, 1, rev).Distance
	if want := map[graph.ID]int{a: 0, b: 1, c: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("from a at depth 1: %v; want %v (nothing past the depth)", got, want)
	}
	got = Traverse(s, []graph.ID{d}, 1, rev).Distance
	if want := map[graph.ID]int{d: 0, c: 1}; !reflect.DeepEqual(got, want) {
		t.Errorf("from d at depth 1: %v; want %v (the in-edge walked)", got, want)
	}
}

// TestTraverse_TheCapLeavesOutTheFarthest: a traversal reaches at most its
// cap of nodes past the seeds, and what it leaves out is the farthest. A hub
// calls three functions and each of those calls two more: nine nodes past
// the seed, three at one hop and six at two. Capped at four, every node at
// one hop is reached and one at two; capped at two, two at one hop and none
// at two; capped at none, the seeds alone. Traverse's own cap
// (MaxNeighborhood) is above the nine, so it reaches them all. Break: stop
// the walk by its depth alone, and each capped walk reaches all nine.
func TestTraverse_TheCapLeavesOutTheFarthest(t *testing.T) {
	rev := graph.RevCommit("c1")
	s := graph.NewStore()
	sym := func(name string) graph.ID {
		id := graph.ID("sym:py:.:func:m." + name)
		s.AssertNode(graph.Node{ID: id, Kind: "sym", Tier: graph.Algorithmic, Conf: 1, Rev: rev})
		return id
	}
	calls := func(src, dst graph.ID) {
		s.AssertEdge(graph.Edge{Src: src, Pred: graph.Calls, Dst: dst, Tier: graph.Algorithmic, Conf: 1, Rev: rev})
	}
	hub := sym("hub")
	for _, mid := range []string{"a", "b", "c"} {
		m := sym(mid)
		calls(hub, m)
		for _, leaf := range []string{"1", "2"} {
			calls(m, sym(mid+leaf))
		}
	}
	at := func(nb Neighborhood) [3]int {
		var n [3]int
		for _, d := range nb.Distance {
			n[d]++
		}
		return n
	}
	for _, c := range []struct {
		most int
		want [3]int
	}{{4, [3]int{1, 3, 1}}, {2, [3]int{1, 2, 0}}, {0, [3]int{1, 0, 0}}, {9, [3]int{1, 3, 6}}} {
		if got := at(traverse(s, []graph.ID{hub}, 2, rev, c.most)); got != c.want {
			t.Errorf("capped at %d: %v nodes at distance 0, 1, 2; want %v", c.most, got, c.want)
		}
	}
	if got, want := at(Traverse(s, []graph.ID{hub}, 2, rev)), [3]int{1, 3, 6}; got != want || MaxNeighborhood < 9 {
		t.Errorf("Traverse: %v nodes at distance 0, 1, 2; want %v under a cap of %d", got, want, MaxNeighborhood)
	}
}
