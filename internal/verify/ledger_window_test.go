package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The ledger's window rows (PF-PG13).

// inAgent is c made by the subagent agent.
func inAgent(agent string, c call) call {
	c.agent = agent
	return c
}

// scoped is the rows of scope in the ledger at a point of kind at at over r.
func scoped(r *store.Run, scope, kind string, agent *string, at int64, in StopInput) []Obligation {
	v := EvaluateStop(r, nil, nil, Point{Kind: kind, Seq: at, SessionID: "s1", AgentID: agent}, stopNow, in)
	var out []Obligation
	for _, o := range v.Obligations {
		if o.Scope == scope {
			out = append(out, o)
		}
	}
	return out
}

// TestPG7_WatchedScopedToWindow: a red before the commit's window is an
// earlier change's and owes the commit no watched row, though the session's
// row stands; with that red inside the window the row is there, met.
func TestPG7_WatchedScopedToWindow(t *testing.T) {
	r := ordered(t, redRun(1), shc(2, "git commit -m wip"), edit(3, "pkg/a.go"), greenRun(4))
	at := lastSeqOf(r)
	v := EvaluateStop(r, nil, nil, Point{Kind: PointCommit, Seq: at, SessionID: "s1"}, stopNow, StopInput{})
	wantRow(t, rowOf(t, v.Obligations, WatchedRedThenGreen), ObligationMet, declSeq(r, 0), declSeq(r, 2), declSeq(r, 3))
	rows := scoped(r, ScopeCommit, PointCommit, nil, at, StopInput{})
	if len(rows) != 1 || rows[0].Kind != GateAfterWrite {
		t.Fatalf("the commit owes %+v, want gate_after_write alone", rows)
	}
	wantRow(t, rows[0], ObligationMet, declSeq(r, 3))

	whole := runOf(t, redRun(1), edit(2, "pkg/a.go"), greenRun(3))
	for _, kind := range []string{PointCommit, PointPush, PointPR} {
		rows = scoped(whole, ScopeCommit, kind, nil, lastSeqOf(whole), StopInput{})
		if len(rows) != 2 || rows[1].Kind != WatchedRedThenGreen {
			t.Fatalf("%s: with the red in the window it owes %+v, want a watched row too", kind, rows)
		}
		wantRow(t, rows[1], ObligationMet, declSeq(whole, 0), declSeq(whole, 1), declSeq(whole, 2))
	}
}

// TestPG13_ScopeRowsUnknownWhenIncomplete: a window's rows read unknown where
// the session's do: a record not Complete, a state outside States, a source
// outside the named ones. With none of them the row is the table's. A Stop, a
// query and a point with no kind owe no window row.
func TestPG13_ScopeRowsUnknownWhenIncomplete(t *testing.T) {
	path := "pkg/a.go"
	c := classified{writes: []write{{Seq: 12, Path: &path, Class: ClassOf(path), Tool: "Edit"}}}
	run := &store.Run{Declarations: []store.Declaration{{Seq: 12}}}
	at := func(kind string) Snapshot {
		snap := obSnap(obGate(Stale))
		snap.Point.Kind = kind
		return snap
	}
	for _, tc := range []struct {
		name string
		set  func(*Snapshot)
		want ObligationState
	}{
		{"complete", func(*Snapshot) {}, ObligationUnmet},
		{"incomplete", func(s *Snapshot) { s.Recording = Incomplete }, ObligationUnknown},
		{"a state outside States", func(s *Snapshot) { s.Gates[0].State = "bogus" }, ObligationUnknown},
		{"a source outside the named ones", func(s *Snapshot) { s.Gates[0].Source = "bogus" }, ObligationUnknown},
	} {
		snap := at(PointCommit)
		tc.set(&snap)
		rows := scopeObligations(snap, &c, run, StopInput{})
		if len(rows) != 1 || rows[0].Kind != GateAfterWrite || rows[0].State != tc.want {
			t.Errorf("%s: rows %+v, want one gate_after_write, %s", tc.name, rows, tc.want)
		}
	}
	for _, kind := range []string{PointStop, PointQuery, ""} {
		if rows := scopeObligations(at(kind), &c, run, StopInput{}); rows != nil {
			t.Errorf("point %q owes window rows %+v", kind, rows)
		}
	}
}

// TestPG13_WindowIDs: a window row's id holds its scope and its window's
// From, never To; a turn's is TurnObligationID's.
func TestPG13_WindowIDs(t *testing.T) {
	w := Window{Scope: ScopeCommit, From: 5, To: 9}
	id := WindowObligationID(ScopeCommit, GateAfterWrite, "f", w, "")
	if later := WindowObligationID(ScopeCommit, GateAfterWrite, "f", Window{Scope: ScopeCommit, From: 5, To: 12}, ""); later != id {
		t.Errorf("one window, two points: %s and %s", id, later)
	}
	for name, other := range map[string]string{
		"another window":  WindowObligationID(ScopeCommit, GateAfterWrite, "f", Window{Scope: ScopeCommit, From: 6, To: 9}, ""),
		"another scope":   WindowObligationID(ScopeSubtask, GateAfterWrite, "f", w, ""),
		"a unit":          WindowObligationID(ScopeCommit, GateAfterWrite, "f", w, "u"),
		"the session row": ObligationID(ScopeSession, GateAfterWrite, "f"),
	} {
		if other == id {
			t.Errorf("%s shares the id %s", name, id)
		}
	}
	if WindowObligationID(ScopeTurn, GateAfterWrite, "f", w, "u") != TurnObligationID(GateAfterWrite, "f", w, "u") {
		t.Error("a turn row's id is not TurnObligationID's")
	}
}
