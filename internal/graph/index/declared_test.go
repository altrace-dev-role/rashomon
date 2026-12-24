package index

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
)

// TestW7C_M2_AConfigEntryIsReadUnderItsKindsOwnID: the configuration's
// knowledge is a file a clone brings, and an entry was read under any id and
// kind that were not empty: one under a file's id wrote a declared lesson
// over the file's own node, and one of kind "unit" stood in the store as a
// unit. An entry is read only where its id is its kind's prefix and a name,
// as the rows under the knowledge directory are keyed (knowledge.NodeID);
// each other entry makes no node and no edge, and the entry beside them is
// read as before. Break: read every entry whose id and kind are not empty,
// and the file is a lesson.
func TestW7C_M2_AConfigEntryIsReadUnderItsKindsOwnID(t *testing.T) {
	root := shapes(t)
	c := twoLangs
	c.Knowledge = []Knowledge{
		{ID: "file:py/app.py", Kind: knowledge.KindLesson, Title: "over a file", AppliesTo: []string{"unit:py:py"}},
		{ID: "sym:py:py:func:app.run", Kind: "sym", Title: "over a symbol"},
		{ID: "les:X", Kind: "unit", Title: "a kind that is none of knowledge's", AppliesTo: []string{"unit:py:py"}},
		{ID: "dec:D1", Kind: knowledge.KindLesson, Title: "another kind's prefix"},
		{ID: ":X", Kind: "note", Title: "no prefix"},
		{ID: "les:", Kind: knowledge.KindLesson, Title: "no name"},
		{ID: "les", Kind: knowledge.KindLesson, Title: "no colon"},
		{ID: "les:B227", Kind: knowledge.KindLesson, Title: "kept", AppliesTo: []string{"file:py/app.py"}},
		{ID: "dec:D161", Kind: knowledge.KindDecision, Title: "kept too"},
	}
	r, err := Build(root, "c1", c)
	if err != nil {
		t.Fatal(err)
	}
	rev := graph.RevCommit("c1")
	for id, want := range map[graph.ID]struct {
		kind string
		tier graph.Tier
	}{
		"file:py/app.py":         {"file", graph.Algorithmic},
		"sym:py:py:func:app.run": {"sym", graph.Algorithmic},
		"les:B227":               {knowledge.KindLesson, graph.Declared},
		"dec:D161":               {knowledge.KindDecision, graph.Declared},
	} {
		n, ok := r.Store.Node(id, rev)
		if !ok || n.Kind != want.kind || n.Tier != want.tier || (want.tier != graph.Declared && n.Attrs["title"] != "") {
			t.Errorf("%s = %+v, %v; want kind %s at tier %s, and no entry's title on the code's node", id, n, ok, want.kind, want.tier)
		}
	}
	for _, id := range []graph.ID{"les:X", "dec:D1", ":X", "les:", "les"} {
		if n, ok := r.Store.Node(id, rev); ok {
			t.Errorf("%s = %+v; want no node of an entry that is not under its kind's own id", id, n)
		}
	}
	for _, src := range []graph.ID{"file:py/app.py", "les:X"} {
		if es := r.Store.Out(src, rev, graph.AppliesTo); len(es) != 0 {
			t.Errorf("%s applies to %d nodes; want no edge of an entry not read", src, len(es))
		}
	}
	if _, ok := r.Store.Edge("les:B227", graph.AppliesTo, "file:py/app.py", rev); !ok {
		t.Error("les:B227 does not apply to file:py/app.py; want the entry under its own id read whole")
	}
}
