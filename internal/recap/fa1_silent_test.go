package recap

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestFA1_ANeverRunGateWithNoUncheckedRepositoryStaysSilent is the scope of
// the F-A change, the control half of cmd/rashomon's TestFA1_ rows: a turn
// that edited a file (FilesEdited 1) beside a gate with no run, and edited
// nowhere else that no check counts (no also-unchecked repository), still
// prints nothing, on the value line and on the done flag. The files lead alone
// is no sentence the record owes: INFER-FALSE1 (B303) keeps a gate that never
// ran out of the line, and F-A lets only S1's clause for a repository where
// nothing is known complete it. The verify package sets that root, which
// package recap cannot, so the rows with a root are in cmd/rashomon.
// Break: return the files lead at the no-run exit whether or not the turn
// edited where no check counts (unverified's LastRun == nil branch).
func TestFA1_ANeverRunGateWithNoUncheckedRepositoryStaysSilent(t *testing.T) {
	turn := verify.TurnCounts{PathsWritten: 1, FirstSeq: 1}
	absent := gateAt("pytest:test", "test", verify.Absent, verify.EmptyRun, 0, nil)
	absent.LastRun = nil
	v := viewOf(verify.RowUnverified, turn, absent)
	v.Scan = verify.ClaimScan{Claims: []verify.ClaimVerdict{{Class: verify.ClaimDone, Strict: true, Verdict: verify.Verdict(verify.Absent)}}}
	if n := v.Turn.FilesEdited(); n != 1 {
		t.Fatalf("premise: the arrangement edits %d files, want 1, or the row reaches no files lead", n)
	}
	if root, has := v.Summary.AlsoUnchecked(); has {
		t.Fatalf("premise: the view has an also-unchecked root %q", root)
	}
	if got := ValueLine(v, Impact{}, "sess-1", false); got != "" {
		t.Errorf("value line %q, want nothing: the gate has no run and no repository is unchecked", got)
	}
	if got, ok := DoneFlag(v, "sess-1", false); ok || got != "" {
		t.Errorf("done flag %q, %v, want nothing: the gate has no run and no repository is unchecked", got, ok)
	}
}
