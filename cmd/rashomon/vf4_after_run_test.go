package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rows D2 and D4 of the after_run repair (shape.VerdictFlagsRulesVersion):
// a line whose two runs differ only by a verdict flag (pytest's -q) is one
// runner group as it runs and two as written. The declaration is the current
// reading's group whole, its status, kind, after_run and whether it has a
// digest at all; only the digest's words are as written.

// vf4Runs is the two runs of rows B1 and B2: pytest with and without -q, each
// piped to tail, which hides its exit status and keeps its summary.
const vf4Runs = "pytest -q tests 2>&1 | tail -3; pytest tests 2>&1 | tail -3"

// vf4Edit is what `sed -i s/a/b/ app/core.py` does to vrPython's file: the
// first a of each line becomes b.
func (x *vrFx) vf4Edit() {
	x.t.Helper()
	x.file("app/core.py", "def bdd(a, b):\n    return b + b\n")
}

// vf4Land lands command as session "s"'s one Bash call in a Python project
// with no command established, so every gate is required. The call's effect
// on the disk, vf4Edit, lands between its two hooks, and each of its two
// pytest runs prints a pass.
func vf4Land(t *testing.T, command string) *vrFx {
	t.Helper()
	x := vrArranged(t, vrNone)
	x.run("s", vrCall{tool: "Bash", input: lwBash(command), stdout: vrPass + vrPass, effect: x.vf4Edit})
	return x
}

// vf4Call is the declaration of session "s"'s one call and its execution
// record, as the store holds them.
func (x *vrFx) vf4Call() (store.Declaration, store.Execution) {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, "s")
	if err != nil {
		x.t.Fatal(err)
	}
	if len(run.Declarations) != 1 {
		x.t.Fatalf("premise: %d declarations, want the one call", len(run.Declarations))
	}
	d := run.Declarations[0]
	for i := len(run.Executions) - 1; i >= 0; i-- {
		if run.Executions[i].ToolUseID == d.ToolUseID {
			return d, run.Executions[i]
		}
	}
	x.t.Fatalf("premise: the call %s has no execution record", d.ToolUseID)
	return d, store.Execution{}
}

// vf4Family is the family session "s"'s one call keys as it ran: the
// execution's runner digest at the declaration's location.
func (x *vrFx) vf4Family() string {
	x.t.Helper()
	d, e := x.vf4Call()
	if e.RunnerDigest == nil || d.CWDDigest == "" {
		x.t.Fatalf("premise: the call ran no runner with a digest (%v) at a location (%q)", e.RunnerDigest, d.CWDDigest)
	}
	return *e.RunnerDigest + "@" + d.CWDDigest
}

// vf4Inferred is the inferred gate's row of gates, and whether there is one.
// A session with no command established and no index has no row of the run's
// family; the inferred gate is the row the run's pass and the sed move.
func vf4Inferred(gates []verify.GateState) (verify.GateState, bool) {
	for _, g := range gates {
		if g.Gate == verify.InferredGateID {
			return g, true
		}
	}
	return verify.GateState{}, false
}

// TestVF4b_ATestPassBeforeAnEditOnItsLineIsNotVerified: row D2, B1 through
// the real hooks and the Stop. One call runs pytest twice, the two runs apart
// only by -q, then edits app/core.py with sed; both runs print a pass. As
// written the line has two hidden groups and so no after_run: the sed stood at
// the declaration's seq, before the runs, and their pass covered it, a false
// "verified". The current reading's one group carries the sed as its
// after_run, so the sed counts after the green run and the row is stale. The
// control is the sed first, then the two runs: verified, its row green.
// Break: take the declaration's after_run from the reading as written.
func TestVF4b_ATestPassBeforeAnEditOnItsLineIsNotVerified(t *testing.T) {
	t.Run("edit-after-the-runs", func(t *testing.T) {
		x := vf4Land(t, vf4Runs+"; sed -i s/a/b/ app/core.py")
		x.vf4Family()
		v, line := x.stop("s")
		x.show("s", v, line)
		g, ok := vf4Inferred(v.Snap.Gates)
		if !ok {
			t.Fatalf("premise: no %s row: %+v", verify.InferredGateID, v.Snap.Gates)
		}
		if g.State == verify.Green || g.WritesSinceGreen < 1 {
			t.Errorf("the run's row is %v with %d writes since green, want the sed after the green run counted", g.State, g.WritesSinceGreen)
		}
		if vrSaysVerified(line) || v.Summary.Row == verify.RowVerified {
			t.Errorf("the turn reads verified (row %v) where the sed came after the tests; line:\n%s", v.Summary.Row, line)
		}
	})
	t.Run("control-edit-before-the-runs", func(t *testing.T) {
		x := vf4Land(t, "sed -i s/a/b/ app/core.py; "+vf4Runs)
		x.vf4Family()
		v, line := x.stop("s")
		x.show("s", v, line)
		g, ok := vf4Inferred(v.Snap.Gates)
		if !ok || g.State != verify.Green || g.WritesSinceGreen != 0 {
			t.Errorf("the run's row %+v (%v), want it green with no write since: the sed came before the tests", g, ok)
		}
		if !vrSaysVerified(line) {
			t.Errorf("want verified for an edit followed by two passing runs; line:\n%s", line)
		}
	})
}

// TestVF4d_AMaskedLineWithADigestKeepsItsCallState: row D4, B2. The B1 line
// with ./fix.sh in place of the sed: a stage whose writes no word names. The
// pre hook takes the before-call table only where the declaration has a runner
// digest (handle.go), so a declaration with none left call_state null, and the
// script's writes after the runs counted as no write. With the current
// reading's group the declaration has a digest, the call a before-call table,
// and its execution a call_state, moved by what the call did to the disk.
// Break: give the declaration no digest where the line as written has two
// hidden groups.
func TestVF4d_AMaskedLineWithADigestKeepsItsCallState(t *testing.T) {
	x := vf4Land(t, vf4Runs+"; ./fix.sh")
	d, e := x.vf4Call()
	if d.Shape.RunnerDigest == nil {
		t.Errorf("the declaration of %q has no runner digest, so its PreToolUse took no before-call table", vf4Runs+"; ./fix.sh")
	}
	if e.CallState == nil || *e.CallState != store.CallStateMoved {
		t.Errorf("the execution's call_state is %s, want %s: the call moved app/core.py", vrDeref(e.CallState), store.CallStateMoved)
	}
}
