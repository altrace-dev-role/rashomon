package knowledge_test

import (
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/hook"
)

// TestW10_AnEndedApprovalIsHeld (M2): a row a person trusted is sent until its
// invalid_at and held after it, with the index and the bindings as they were;
// and a row of a moved invalid_at, once indexed, is not the row trusted.
// Break: leave Expired out of Indexed, and the row is trusted for good.
func TestW10_AnEndedApprovalIsHeld(t *testing.T) {
	t.Parallel()
	const repo, rid = "/r/one", "github.com/x/y"
	rev := graph.RevCommit("C1")
	end := time.Now().Add(2 * time.Second)
	row := knowledge.Row{Schema: knowledge.Schema, ID: "B1", Kind: knowledge.KindLesson, Title: "t", Clause: "c",
		Status: knowledge.StatusApproved, Tier: knowledge.TierDeclared, InvalidAt: end.Format(time.RFC3339Nano)}
	index := func(r knowledge.Row) *graph.Store {
		s := graph.NewStore()
		for _, rec := range knowledge.Records([]knowledge.Row{r}, rid, rev) {
			s.AssertNode(*rec.Node)
		}
		return s
	}
	trust := &hook.KnowBindings{}
	for _, it := range hook.KnowState(index(row), rev, []knowledge.Row{row}) {
		trust.Bind(it.Binding(repo, 1))
	}
	hold := func(s *graph.Store, r knowledge.Row) hook.KnowHold {
		return hook.HoldKnowledge(s, rev, func() string { return repo }, func() []knowledge.Row { return []knowledge.Row{r} },
			func() *hook.KnowBindings { return trust })
	}
	before, stale := index(row), index(row)
	if h := hold(before, row); len(h.Rows) != 1 || len(h.Held) != 0 {
		t.Fatalf("premise: before its end the row is not trusted: %+v", h)
	}
	moved := row
	moved.InvalidAt = end.Add(24 * time.Hour).Format(time.RFC3339Nano)
	if h := hold(index(moved), moved); len(h.Rows) != 0 || len(h.Held) != 1 {
		t.Errorf("a row whose end was moved is trusted still: %+v", h)
	}
	time.Sleep(time.Until(end) + 10*time.Millisecond)
	if h := hold(stale, row); len(h.Rows) != 0 || len(h.Held) != 1 {
		t.Errorf("past its end the row is trusted still: %+v", h)
	}
	if _, ok := stale.Node("les:B1", rev); ok {
		t.Error("past its end the index still gives the row's node to a reader")
	}
}
