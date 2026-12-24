package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
)

// TestPG13_SubtaskWindowFiltersAgent: a subagent's window starts at its own
// first call and its rows read its own calls alone, so one that only read
// while another edited and failed the tests owes nothing, though its window
// spans both. An agent with no call has the empty window.
func TestPG13_SubtaskWindowFiltersAgent(t *testing.T) {
	r := runOf(t, inAgent("a1", tool(1, "Read", shape.VerbRead)), inAgent("a2", edit(2, "pkg/a.go")), inAgent("a2", redRun(3)))
	at := lastSeqOf(r)
	for agent, first := range map[string]int64{"a1": declSeq(r, 0), "a2": declSeq(r, 1), "a3": at + 1} {
		want := Window{Scope: ScopeSubtask, From: first, To: at}
		if w := SubtaskWindow(r, agent, at); w != want {
			t.Errorf("%s's window %+v, want %+v", agent, w, want)
		}
	}
	for _, agent := range []string{"a1", "a3"} {
		if rows := scoped(r, ScopeSubtask, PointSubagentStop, &agent, at, StopInput{}); len(rows) != 0 {
			t.Errorf("%s owes %+v, want nothing: it wrote nothing and ran no gate", agent, rows)
		}
	}
	wrote := "a2"
	rows := scoped(r, ScopeSubtask, PointSubagentStop, &wrote, at, StopInput{})
	if len(rows) != 2 || rows[0].Kind != GateAfterWrite || rows[1].Kind != WatchedRedThenGreen {
		t.Fatalf("a2 owes %+v, want gate_after_write and watched_red_then_green", rows)
	}
	wantRow(t, rows[0], ObligationUnmet, declSeq(r, 2))
	wantRow(t, rows[1], ObligationOpen, declSeq(r, 2))
	w := SubtaskWindow(r, wrote, at)
	if want := WindowObligationID(ScopeSubtask, GateAfterWrite, testFamily, w, ""); rows[0].ID != want {
		t.Errorf("id %s, want the window's %s", rows[0].ID, want)
	}
}

// TestPG13_SubtaskPointStartsAfterTheLastUpdate: a finished subtask's window
// starts after the task-list update before it, or after SinceSeq where the
// caller gives one.
func TestPG13_SubtaskPointStartsAfterTheLastUpdate(t *testing.T) {
	r := runOf(t, edit(1, "pkg/a.go"), greenRun(2), tool(3, "TodoWrite", shape.VerbUnknown), tool(4, "Read", shape.VerbRead))
	at := lastSeqOf(r)
	want := Window{Scope: ScopeSubtask, From: declSeq(r, 3), To: at}
	if w := SubtaskWindow(r, "", at); w != want {
		t.Errorf("window %+v, want %+v", w, want)
	}
	if rows := scoped(r, ScopeSubtask, PointSubtask, nil, at, StopInput{}); len(rows) != 0 {
		t.Errorf("a subtask that only read owes %+v", rows)
	}
	before := landedAt(t, r, 2)
	if rows := scoped(r, ScopeSubtask, PointSubtask, nil, before, StopInput{}); len(rows) != 1 || rows[0].State != ObligationMet {
		t.Errorf("before the update the window owes %+v, want gate_after_write met", rows)
	}
	if rows := scoped(r, ScopeSubtask, PointSubtask, nil, before, StopInput{SinceSeq: declSeq(r, 0)}); len(rows) != 0 {
		t.Errorf("past the edit the window owes %+v, want nothing", rows)
	}
}
