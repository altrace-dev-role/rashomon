package graph

import (
	"slices"
	"testing"
)

// TestHold_DeletesInPlace: Hold deletes the versions it is told to, in
// place. A node key left with no version leaves the store, one with a
// version left keeps it; an edge key left with no version leaves the store
// and its source's out list and its destination's in list, while the
// source's and destination's other keys stand. The source and destination
// are read before slices.DeleteFunc, which zeroes the elements it removes:
// read after it, they are "" and the lists keep a key the store no longer
// holds.
func TestHold_DeletesInPlace(t *testing.T) {
	c1, c2 := RevCommit("C1"), RevCommit("C2")
	s := NewStore()
	s.AssertNode(Node{ID: "les:a", Kind: "lesson", Rev: c1})
	s.AssertNode(Node{ID: "file:b", Kind: "file", Rev: c1})
	s.AssertNode(Node{ID: "file:b", Kind: "lesson", Rev: c2})
	held := Edge{Src: "les:a", Pred: AppliesTo, Dst: "file:b", Rev: c1}
	kept := Edge{Src: "les:a", Pred: Calls, Dst: "file:b", Rev: c1}
	s.AssertEdge(held)
	s.AssertEdge(kept)
	twice := Edge{Src: "file:b", Pred: AppliesTo, Dst: "file:c", Rev: c1}
	s.AssertEdge(twice)
	s.AssertEdge(Edge{Src: "file:b", Pred: AppliesTo, Dst: "file:c", Rev: c2})

	s.Hold(func(n Node) bool { return n.Kind == "lesson" },
		func(e Edge) bool { return e.Src == "les:a" && e.Pred == AppliesTo || e.Rev == c2 })

	if _, ok := s.nodes["les:a"]; ok {
		t.Error("les:a has no version left and is still in the store")
	}
	if vs := s.nodes["file:b"]; len(vs) != 1 || vs[0].Kind != "file" {
		t.Errorf("file:b = %+v, want its one file version", vs)
	}
	if _, ok := s.edges[held.Key()]; ok {
		t.Error("the held edge's key is still in the store")
	}
	if !slices.Equal(s.out["les:a"], []string{kept.Key()}) || !slices.Equal(s.in["file:b"], []string{kept.Key()}) {
		t.Errorf("out[les:a] = %q, in[file:b] = %q, want the kept edge's key alone in each", s.out["les:a"], s.in["file:b"])
	}
	if vs := s.edges[twice.Key()]; len(vs) != 1 || vs[0].Rev != c1 {
		t.Errorf("the twice-written edge = %+v, want its C1 version alone", vs)
	}
	if !slices.Contains(s.out["file:b"], twice.Key()) || !slices.Contains(s.in["file:c"], twice.Key()) {
		t.Error("an edge key with a version left lost its out or in entry")
	}
	if got := s.Out("les:a", c2, AppliesTo); len(got) != 0 {
		t.Errorf("Out(les:a, applies_to) = %+v after the hold, want none", got)
	}
}

// TestHold_DropsNothingAllocatesNothing: a hold that matches no version
// writes nothing, so a repository whose index every reader trusts pays one
// pass beside its load and no allocation.
func TestHold_DropsNothingAllocatesNothing(t *testing.T) {
	c1 := RevCommit("C1")
	s := NewStore()
	for _, id := range []ID{"les:a", "file:b", "file:c"} {
		s.AssertNode(Node{ID: id, Kind: "file", Rev: c1})
	}
	s.AssertEdge(Edge{Src: "les:a", Pred: AppliesTo, Dst: "file:b", Rev: c1})
	s.AssertEdge(Edge{Src: "file:b", Pred: Calls, Dst: "file:c", Rev: c1})
	never := func(Node) bool { return false }
	neverEdge := func(Edge) bool { return false }
	if n := testing.AllocsPerRun(20, func() { s.Hold(never, neverEdge) }); n != 0 {
		t.Errorf("Hold that drops nothing allocated %v times per run, want 0", n)
	}
	if len(s.nodes) != 3 || len(s.edges) != 2 {
		t.Errorf("store = %d nodes, %d edges after a hold that drops nothing, want 3 and 2", len(s.nodes), len(s.edges))
	}
}

// TestNodeIDs_AnyRevisionSorted: NodeIDs names an id once when any of its
// versions, at any revision, is one keep reports, in sorted order.
func TestNodeIDs_AnyRevisionSorted(t *testing.T) {
	s := NewStore()
	s.AssertNode(Node{ID: "z", Kind: "lesson", Rev: RevCommit("C1")})
	s.AssertNode(Node{ID: "a", Kind: "file", Rev: RevCommit("C1")})
	s.AssertNode(Node{ID: "a", Kind: "lesson", Rev: RevCommit("C2")})
	s.AssertNode(Node{ID: "m", Kind: "file", Rev: RevCommit("C1")})
	got := s.NodeIDs(func(n Node) bool { return n.Kind == "lesson" })
	if !slices.Equal(got, []ID{"a", "z"}) {
		t.Errorf("NodeIDs = %v, want [a z]", got)
	}
}
