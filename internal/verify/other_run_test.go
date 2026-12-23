package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// failedElsewhere is a call at seq and location whose output holds a runner's
// failing summary, read at rules version version: in other words where other
// is set, else a wrapper's.
func failedElsewhere(seq int64, location string, other bool, version int) *lineRun {
	exec := seq + 1
	c := &lineRun{gateRun: gateRun{Seq: seq, ExecSeq: &exec, ToolUseID: "toolu_f", Location: location, Outcome: store.ExecOK,
		Output: &store.GateOutput{Kind: outSummaryFail, Parser: "jest"}}, wrapper: true}
	c.readLater(other, &store.Execution{RulesVersion: version})
	return c
}

// TestFR31_ADoubtIsTheLastWordOnly: a failing run in another call makes a
// delegate's gate unknown where it came after the gate's pass, or after the
// last edit of a gate not run since, at the gate's location and from rules
// version 31 on. A red stays red, a later own run stands, and an edit after
// it leaves the gate as it was. Break: drop any term.
func TestFR31_ADoubtIsTheLastWordOnly(t *testing.T) {
	path := "src/a.js"
	edit := func(seq int64) write { return write{Seq: seq, Path: &path, Class: ClassSource, Tool: "Edit"} }
	own := func(seq int64, kind string) gateRun {
		exec := seq + 1
		return gateRun{Seq: seq, ExecSeq: &exec, ToolUseID: "toolu_r", Outcome: store.ExecOK, FromOutput: true,
			Output: &store.GateOutput{Kind: kind, Parser: "jest"}}
	}
	npm := declaredGate{id: InferredGateID, kind: "test", location: "here", delegate: true}
	jest := declaredGate{id: InferredGateID, kind: "test", location: "here", program: "jest"}
	for _, c := range []struct {
		name  string
		gate  declaredGate
		fr    []gateRun
		call  *lineRun
		edits []write
		state State
		wrap  WrapWord
	}{
		{"after the pass", npm, []gateRun{own(3, outSummaryPass)}, failedElsewhere(5, "here", true, 31), []write{edit(1)}, Unknown, WrapDoubt},
		{"after the pass, a script", npm, []gateRun{own(3, outSummaryPass)}, failedElsewhere(5, "here", false, 31), []write{edit(1)}, Unknown, WrapDoubt},
		{"not run since the edit", npm, nil, failedElsewhere(5, "here", true, 31), []write{edit(3)}, Unknown, WrapDoubt},
		{"stale", npm, []gateRun{own(1, outSummaryPass)}, failedElsewhere(5, "here", true, 31), []write{edit(3)}, Unknown, WrapDoubt},
		{"before the last edit", npm, nil, failedElsewhere(2, "here", true, 31), []write{edit(3)}, Absent, WrapNone},
		{"before the gate's own pass", npm, []gateRun{own(7, outSummaryPass)}, failedElsewhere(5, "here", true, 31), []write{edit(1)}, Green, WrapNone},
		{"after a red", npm, []gateRun{own(3, outSummaryFail)}, failedElsewhere(5, "here", true, 31), []write{edit(1)}, Red, WrapNone},
		{"at another location", npm, []gateRun{own(3, outSummaryPass)}, failedElsewhere(5, "there", true, 31), []write{edit(1)}, Green, WrapNone},
		{"a script's, at version 30", npm, []gateRun{own(3, outSummaryPass)}, failedElsewhere(5, "here", false, 30), []write{edit(1)}, Green, WrapNone},
		{"a runner's gate", jest, []gateRun{own(3, outSummaryPass)}, failedElsewhere(5, "here", true, 31), []write{edit(1)}, Green, WrapNone},
	} {
		var doubt *lineRun
		if c.gate.doubtedBy(c.call) {
			doubt = c.call
		}
		s := c.gate.state(c.fr, nil, doubt, c.edits, nil, "", 10, nil)
		var wrap WrapWord
		if s.LastRun != nil {
			wrap = s.LastRun.Wrapped
		}
		if s.State != c.state || wrap != c.wrap {
			t.Errorf("%s: state %s, wrapped %d, want %s, %d", c.name, s.State, wrap, c.state, c.wrap)
		}
	}
	if WrapDoubt.String() != "unread" {
		t.Errorf("a doubt is written %q, want unread: no printed record gains a word", WrapDoubt)
	}
}

// TestFR31_AnotherRunnersFailureTouchesNoGate: a failing go test in words no
// list reads is no candidate for a gate of another runner, which reads as it
// did, and never as a call whose output named no run.
func TestFR31_AnotherRunnersFailureTouchesNoGate(t *testing.T) {
	c := failedElsewhere(5, "here", true, shape.AnyWordsRulesVersion)
	if unreadCandidate(c) {
		t.Error("a failing run in other words is an unread call for the gates it does not name")
	}
	if script := failedElsewhere(5, "here", false, shape.AnyWordsRulesVersion); !unreadCandidate(script) {
		t.Error("a script's call is no unread call")
	}
	pytest := declaredGate{location: "here", program: "pytest"}
	if pytest.readBy(c) || pytest.doubtedBy(c) {
		t.Error("jest's failure is bound to pytest's gate")
	}
}
