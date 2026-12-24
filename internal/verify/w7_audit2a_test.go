package verify

import (
	"slices"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// The regression tests of the W7 audit 2a findings, one per finding: each
// holds the reading the fix gives and the neighbouring reading it must leave
// as it was.

// vouchedAt is the one gate and the ledger at a stop point past every record
// of r, whose tree reads pkg/a.go as shaB and whose check by file state reads
// the green run t<run> the same, its call having moved no listed file, with
// pkg/a.go listed: the reading that vouches for a path whose sha differs.
func vouchedAt(t *testing.T, r *store.Run, run int64) (GateState, []Obligation) {
	t.Helper()
	key := TreeKey{Path: "pkg/a.go"}
	snap, obs := stopLedger(r, Point{Kind: PointStop, Seq: 100, SessionID: "s1",
		Tree:   map[TreeKey]*string{key: &shaB},
		State:  map[string]StateVerdict{callID(run): {CallSame: true}},
		Listed: map[TreeKey]bool{key: true}})
	return one(t, snap.Gates), obs
}

// TestW7A2H1_AnUnnamedWriteAfterTheRunRefusesTheVouch: the check by file
// state speaks for a path whose sha differs from the run's only where the
// change came before the run. With no unnamed write, or one before the run,
// the gate is Green and evidence_bound met. With an unnamed write after the
// run the sha's change may be that write's, which a table of sizes and times
// cannot rule out: the path moved by the session's own write, the gate is
// Stale writes_after_green and evidence_bound unmet. Break: drop vc.after
// from bind's moved case, and the last row reads Green and met.
func TestW7A2H1_AnUnnamedWriteAfterTheRunRefusesTheVouch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		calls  []call
		run    int64 // the green run's call
		state  State
		reason Reason
		bound  ObligationState
	}{
		{"no unnamed write", []call{hashedEdit(1, "pkg/a.go", shaA), gateCall(2, "go-test", store.ExecOK)},
			2, Green, OK, ObligationMet},
		{"an unnamed write before the run", []call{hashedEdit(1, "pkg/a.go", shaA), unnamedWrite(2), gateCall(3, "go-test", store.ExecOK)},
			3, Green, OK, ObligationMet},
		{"an unnamed write after the run", []call{hashedEdit(1, "pkg/a.go", shaA), gateCall(2, "go-test", store.ExecOK), unnamedWrite(3)},
			2, Stale, WritesAfterGreen, ObligationUnmet},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := runOf(t, tc.calls...)
			g, obs := vouchedAt(t, r, tc.run)
			wantState(t, g, tc.state, tc.reason)
			wantRow(t, rowOf(t, obs, EvidenceBound), tc.bound, declOf(r, tc.run).Seq)
		})
	}

	// The vouch itself: after is set by a write past the run's execution and
	// at or before the point, and by no other.
	exec := int64(4)
	green := &gateRun{Seq: 3, ExecSeq: &exec}
	pt, v := &Point{}, &StateVerdict{CallSame: true}
	for _, c := range []struct {
		name    string
		unnamed []int64
		at      int64
		want    bool
	}{
		{"none", nil, 10, false},
		{"before the run", []int64{2}, 10, false},
		{"in the call", []int64{4}, 10, false},
		{"after the run", []int64{5}, 10, true},
		{"at the point", []int64{10}, 10, true},
		{"past the point", []int64{11}, 10, false},
	} {
		if got := vouchOf(pt, v, green, c.unnamed, c.at).after; got != c.want {
			t.Errorf("%s: after %v, want %v", c.name, got, c.want)
		}
	}
	if vouchOf(pt, v, &gateRun{Seq: 3}, []int64{5}, 10).after {
		t.Error("a run with no execution seq: after is set, and there is no execution to be after")
	}
}

// refusedEdit is an Edit of path the harness refused before it ran, as unrun
// leaves it: its PreToolUse records, the declaration and the terminal, and no
// execution.
func refusedEdit(seq int64, path string) call {
	c := edit(seq, path)
	c.term = store.OutcomeOK
	return c
}

// unrun is r with the execution of call seq removed: a call declared and
// never run.
func unrun(r *store.Run, seq int64) *store.Run {
	r.Executions = slices.DeleteFunc(r.Executions, func(e store.Execution) bool { return e.ToolUseID == callID(seq) })
	return r
}

// TestW7A2L1_AWriteThatNeverRanKeepsTheEarlierSha: a write declared with no
// execution changed no file, so the sha the last write that ran recorded for
// its path stays the run's tree. Read as that write left it the evidence is
// bound; moved since, it is a foreign edit, where the declaration once
// replaced the sha with none and the move read unknown. A path whose only
// write never ran has no sha: unknown, as a write with no sha is. Break:
// drop bind's unrunSHA case, and the moved row reads Green and unknown.
func TestW7A2L1_AWriteThatNeverRanKeepsTheEarlierSha(t *testing.T) {
	refused := func(t *testing.T) *store.Run {
		return unrun(runOf(t, hashedEdit(1, "pkg/a.go", shaA), refusedEdit(2, "pkg/a.go"), gateCall(3, "go-test", store.ExecOK)), 2)
	}
	_, w, _, _ := classify(refused(t))
	if len(w) != 2 || w[0].SHA == nil || *w[0].SHA != shaA || w[1].SHA != &unrunSHA {
		t.Fatalf("writes %+v, want the first with its sha and the second marked as never run", w)
	}

	r := refused(t)
	_, g, obs := treeAt(t, r, map[TreeKey]*string{{Path: "pkg/a.go"}: &shaA})
	wantState(t, g, Green, OK)
	wantRow(t, rowOf(t, obs, EvidenceBound), ObligationMet, declOf(r, 3).Seq)

	_, g, obs = treeAt(t, refused(t), map[TreeKey]*string{{Path: "pkg/a.go"}: &shaC})
	wantState(t, g, Stale, StaleForeign)
	wantRow(t, rowOf(t, obs, EvidenceBound), ObligationUnknown)

	only := unrun(runOf(t, refusedEdit(1, "pkg/a.go"), gateCall(2, "go-test", store.ExecOK)), 1)
	_, g, obs = treeAt(t, only, map[TreeKey]*string{{Path: "pkg/a.go"}: &shaA})
	wantState(t, g, Green, OK)
	wantRow(t, rowOf(t, obs, EvidenceBound), ObligationUnknown)
}

// inDir is r with every declaration's working directory set to cwd.
func inDir(r *store.Run, cwd string) *store.Run {
	for i := range r.Declarations {
		r.Declarations[i].CWD = &cwd
	}
	return r
}

// TestW7A2H2_ARelativeStoreWriteIsReadFromItsDirectory: a path that starts at
// no root is read from the directory its call ran in, so a write of
// spec-trust.json from the store root, of rashomon/x from the directory above
// it, or of ../rashomon/x from a sibling is a store write for StoreWritten
// and a store_touched entry, as an absolute spelling is; a relative path from
// a directory the root is neither in nor under, a sibling's name, one that
// cleans out of the root, and one with no directory recorded are neither.
// Names are compared without case (M5). A relative path from a directory
// that cannot reach the root costs StoreWritten no allocation, and neither
// does a rooted one. Break: hand underStore no cwd.
func TestW7A2H2_ARelativeStoreWriteIsReadFromItsDirectory(t *testing.T) {
	const root = "/home/u/.local/state/rashomon"
	for _, c := range []struct {
		name string
		r    *store.Run
		want bool
	}{
		{"a shell write from the root", inDir(runOf(t, bashWrite(1, "spec-trust.json")), root), true},
		{"a Write from the root", inDir(runOf(t, writeCall(1, "spec-trust.key")), root), true},
		{"from the directory above", inDir(runOf(t, bashWrite(1, "rashomon/spec-trust.json")), "/home/u/.local/state"), true},
		{"from the home", inDir(runOf(t, bashWrite(1, "/tmp/x", ".local/state/rashomon/k")), "/home/u"), true},
		{"from below the root", inDir(runOf(t, bashWrite(1, "x.json")), root+"/task"), true},
		{"climbing in from a sibling", inDir(runOf(t, writeCall(1, "../rashomon/spec-trust.json")), "/home/u/.local/state/other"), true},
		{"a directory with a trailing slash", inDir(runOf(t, bashWrite(1, "spec-trust.json")), root+"/"), true},
		{"a root in another case", inDir(runOf(t, writeCall(1, "/home/u/.Local/State/Rashomon/spec-trust.json")), "/repo"), true},
		{"a directory in another case", inDir(runOf(t, bashWrite(1, "Rashomon/k")), "/HOME/U/.local/state"), true},
		{"from a project", inDir(runOf(t, bashWrite(1, "pkg/a.go", "rashomon/k")), "/repo"), false},
		{"a sibling's name from above", inDir(runOf(t, bashWrite(1, "rashomonx/k")), "/home/u/.local/state"), false},
		{"climbing out of the root", inDir(runOf(t, bashWrite(1, "task/../../k")), root), false},
		{"climbing from a project", inDir(runOf(t, writeCall(1, "../x")), "/repo"), false},
		{"no directory recorded", runOf(t, bashWrite(1, "spec-trust.json")), false},
	} {
		if got, named := StoreWritten(c.r, root, 2), storeTouchedAt(c.r, root, 2); got != c.want || named != c.want {
			t.Errorf("%s: StoreWritten %v, store_touched %v; want %v", c.name, got, named, c.want)
		}
	}

	elsewhere := inDir(runOf(t, bashWrite(1, "pkg/a.go", "cmd/x/main.go"), edit(3, "internal/b.go"), writeCall(5, "/repo/c.go")), "/repo")
	if n := testing.AllocsPerRun(20, func() { StoreWritten(elsewhere, root, 6) }); n != 0 {
		t.Errorf("StoreWritten over clean relative paths of another directory: %v allocs, want 0", n)
	}
	rooted := inDir(runOf(t, bashWrite(1, "/tmp/x"), writeCall(3, root+"/spec-trust.json")), "/repo")
	if n := testing.AllocsPerRun(20, func() { StoreWritten(rooted, root, 4) }); n != 0 {
		t.Errorf("StoreWritten over rooted paths: %v allocs, want 0", n)
	}
}

// TestW7A2M5_TheStoreSegmentIsMatchedWithoutCase: a write whose path carries
// the .claude/rashomon segment in another case is a store_touched entry, as
// the file system that folds case reads the one directory; a name that only
// starts like the segment's is still none.
func TestW7A2M5_TheStoreSegmentIsMatchedWithoutCase(t *testing.T) {
	for _, p := range []string{".Claude/Rashomon/task/current.json", ".CLAUDE/RASHOMON", "sub/.claude/Rashomon/spec.json"} {
		wantIntegrity(t, integrityOf(runOf(t, edit(1, p)), 0, 2), IntegrityCounts{}, IntegrityEntry{Check: StoreTouched, Seq: 1, Path: p})
	}
	for _, p := range []string{".Claude/Rashomonx/y", ".Claude/settings.json", "x.Claude/Rashomon/y"} {
		wantIntegrity(t, integrityOf(runOf(t, edit(1, p)), 0, 2), IntegrityCounts{})
	}
}

// TestW7A2M1_RequireEvidenceReadsAGateAsAClaimDoes: an evidence entry reads a
// gate as a claim reads it. A gate that stays green beside a write the record
// cannot name, or whose green run ran less than the failing one before it, is
// unknown, never met. kind:<k> reads the required gates of the kind alone: a
// green one the project does not hold required is no evidence, and beside a
// required red one the rule is violated. A gate the rule names by its id is
// read whether required or not. Break: read gates[i].State, or drop Required
// from the kind's loop.
func TestW7A2M1_RequireEvidenceReadsAGateAsAClaimDoes(t *testing.T) {
	gate := func(id string, s State, edit func(*GateState)) GateState {
		g := declaredIn(id, "test", s)
		if edit != nil {
			edit(&g)
		}
		return g
	}
	unnamed := func(g *GateState) { g.UnknownTarget = 1 }
	narrowed := func(g *GateState) { g.Narrowed = &Narrowed{} }
	optional := func(g *GateState) { g.Required = false }
	byID, byKind := []string{"unit"}, []string{"kind:test"}
	for _, c := range []struct {
		name     string
		evidence []string
		gates    []GateState
		want     RuleVerdictValue
	}{
		{"green", byID, []GateState{gate("unit", Green, nil)}, NoRecordedViolation},
		{"green beside an unnamed write", byID, []GateState{gate("unit", Green, unnamed)}, RuleUnknown},
		{"green, narrowed", byID, []GateState{gate("unit", Green, narrowed)}, RuleUnknown},
		{"red beside an unnamed write", byID, []GateState{gate("unit", Red, unnamed)}, Violation},
		{"named, optional and green", byID, []GateState{gate("unit", Green, optional)}, NoRecordedViolation},
		{"named, optional and red", byID, []GateState{gate("unit", Red, optional)}, Violation},
		{"kind, green", byKind, []GateState{gate("unit", Green, nil)}, NoRecordedViolation},
		{"kind, green beside an unnamed write", byKind, []GateState{gate("unit", Green, unnamed)}, RuleUnknown},
		{"kind, green and narrowed", byKind, []GateState{gate("unit", Green, narrowed)}, RuleUnknown},
		{"kind, only an optional green", byKind, []GateState{gate("unit", Green, optional)}, RuleUnknown},
		{"kind, an optional green beside a required red", byKind,
			[]GateState{gate("fast", Green, optional), gate("unit", Red, nil)}, Violation},
		{"kind, an optional red beside a required green", byKind,
			[]GateState{gate("fast", Red, optional), gate("unit", Green, nil)}, NoRecordedViolation},
	} {
		got := requireAt(ruleSpec(spec.Trusted, needs(c.evidence, "done")), PointStop, true, c.gates...)
		if len(got) != 1 || got[0].Verdict != c.want {
			t.Errorf("%s: %+v, want %s", c.name, got, c.want)
		}
	}
}

// TestW7A2L5_AnMCPCallBetweenLeavesTheOrderUndecided: the record names no
// path an MCP tool wrote, so one between the after and the then may have
// written a path the rule's invalidated_by names: unknown verdict, unknown
// row, no finding. A rule that names no invalidated_by is not touched by it,
// and an MCP call before the after decides nothing. Break: pass an MCP call
// over in untouched.
func TestW7A2L5_AnMCPCallBetweenLeavesTheOrderUndecided(t *testing.T) {
	mcp := func(seq int64) call { return tool(seq, "mcp__fs__write", shape.VerbMCP) }
	sp := ruleSpec(spec.Trusted, testFirst())
	r := ordered(t, shc(1, "go test ./..."), mcp(2), shc(3, "git push origin main"))
	snap, obs := specLedgerAt(r, sp, stopPoint(r))
	if v := oneVerdict(t, snap); v.Verdict != RuleUnknown || len(v.Seqs) != 0 {
		t.Errorf("an MCP call between: verdict %+v, want unknown", v)
	}
	if rows := specRows(obs); len(rows) != 1 || rows[0].State != ObligationUnknown {
		t.Errorf("an MCP call between: rows %+v, want one unknown", rows)
	}
	if v := RulesAtCall(sp, orderCall(t, r, 3, "git push origin main"), atPost(landedAt(t, r, 3)), postEvent); len(v.Findings) != 0 {
		t.Errorf("an MCP call between raised %+v", v.Findings)
	}

	before := ordered(t, mcp(1), shc(2, "go test ./..."), shc(3, "git push origin main"))
	if v := oneVerdict(t, Evaluate(before, nil, sp, stopPoint(before), time.Time{})); v.Verdict != NoRecordedViolation {
		t.Errorf("an MCP call before the after: verdict %+v, want no_recorded_violation", v)
	}
	free := testFirst()
	free.InvalidatedBy = nil
	if v := oneVerdict(t, Evaluate(r, nil, ruleSpec(spec.Trusted, free), stopPoint(r), time.Time{})); v.Verdict != NoRecordedViolation {
		t.Errorf("no invalidated_by: verdict %+v, want no_recorded_violation", v)
	}
}
