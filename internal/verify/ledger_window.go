package verify

import "github.com/altrace-dev-role/rashomon/internal/store"

// The ledger's window rows (PF-PG13): what a subagent's stop, a finished
// subtask, a commit, a push or a pull request owes over its own window, after
// the session rows, as the turn's rows follow them at a Stop. Per required
// gate, in snap.Gates order,
//   - gate_after_write, where the window holds a relevant named write the gate
//     covers. It reads the gate's own state at the point, which counts every
//     write of the session, so it is never more favourable than the session's
//     row: another agent's write after the green leaves it unmet.
//   - watched_red_then_green (PF-PG7), where the family's last red is a call
//     of the window; a red before it is an earlier change's.
//
// A subagent's rows read its own calls alone. A gate's window rows read
// unknown where its session rows do (INV-2).

// scopeObligations is the window rows of snap's point; nil at a Stop, whose
// rows are the turn's, at a query and at a point with no kind, and where the
// window is empty. c is the classification snap came from.
func scopeObligations(snap Snapshot, c *classified, run *store.Run, in StopInput) []Obligation {
	w, agent, owed := scopeWindow(&snap.Point, run, c, in.SinceSeq, snap.ProjectRoot)
	if !owed || w.Empty() {
		return nil
	}
	runs, writes := agentCalls(c, agent)
	reds := watches(runs, w.To)
	l := ledger{scope: w.Scope, evidence: make([]int64, 0, 8)}
	for i := range snap.Gates {
		g := &snap.Gates[i]
		if !g.Required {
			continue
		}
		source, known := obligationSource(g.Source)
		start := len(l.rows)
		if wroteInWindow(g, writes, w) && (g.State != Absent || g.LastWrite != nil) {
			l.fromTable(g, source, GateAfterWrite, gateAfterWriteTable)
		}
		if r, ok := watchFor(g, reds); ok && r.red.Seq >= w.From && r.red.Seq <= w.To && byAgent(r.red.AgentID, agent) {
			state, ev, n := watchedRow(r, writes, g.root)
			l.add(g, source, WatchedRedThenGreen, state, ev[:n]...)
		}
		undecided := snap.Recording != Complete || Rank(g.State) < 0 || !known
		for j := start; j < len(l.rows); j++ {
			o := &l.rows[j]
			o.ID = WindowObligationID(w.Scope, o.Kind, idFamily(g), w, "")
			if undecided {
				o.State = ObligationUnknown
			}
		}
	}
	return l.rows
}

// scopeWindow is the window pt owes rows over, the subagent whose calls alone
// it reads ("" for every call), and whether pt owes any. since is the
// boundary before pt as the caller read it, 0 to read it from the record,
// where only a boundary of the project at root counts (lastBoundary).
func scopeWindow(pt *Point, run *store.Run, c *classified, since int64, root string) (w Window, agent string, owed bool) {
	switch pt.Kind {
	case PointSubagentStop:
		if pt.AgentID != nil {
			agent = *pt.AgentID
		}
		return SubtaskWindow(run, agent, pt.Seq), agent, true
	case PointSubtask:
		if since > 0 {
			return windowAfter(run, ScopeSubtask, since, pt.Seq), "", true
		}
		return SubtaskWindow(run, "", pt.Seq), "", true
	case PointCommit, PointPush, PointPR:
		if since == 0 {
			since = lastBoundary(run, c.picks(run), pt.Kind, pt.Seq, root)
		}
		return CommitWindow(run, since, pt.Seq), "", true
	}
	return Window{}, "", false
}

// agentCalls is c's runs and writes made by agent, all of them for "".
func agentCalls(c *classified, agent string) ([]gateRun, []write) {
	if agent == "" {
		return c.runs, c.writes
	}
	var runs []gateRun
	for i := range c.runs {
		if byAgent(c.runs[i].AgentID, agent) {
			runs = append(runs, c.runs[i])
		}
	}
	var writes []write
	for i := range c.writes {
		if byAgent(c.writes[i].agent(), agent) {
			writes = append(writes, c.writes[i])
		}
	}
	return runs, writes
}

// byAgent reports whether a call id names is agent's; "" is every call's.
func byAgent(id *string, agent string) bool {
	return agent == "" || id != nil && *id == agent
}

// wroteInWindow reports whether w holds a relevant named write g covers.
func wroteInWindow(g *GateState, writes []write, w Window) bool {
	for i := range writes {
		if x := &writes[i]; x.Seq >= w.From && owedWrite(g, x, w) {
			return true
		}
	}
	return false
}

// claimSourceFor is where the text a point's claims are read from came from:
// a subagent's stop reads that subagent's last message, any other point the
// session's.
func claimSourceFor(kind string) ClaimSource {
	if kind == PointSubagentStop {
		return SourceSubagentStop
	}
	return SourceFinalMessage
}
