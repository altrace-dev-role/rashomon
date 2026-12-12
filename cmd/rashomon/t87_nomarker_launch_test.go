package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T87, the residual: once an asked-for background launch keeps the class
// its program gives it, a test run, the launch's own outcome, ok, before any
// test has run, must not pair with the failed run before it as a pass. The execution's Backgrounded bit is
// what says so, and the post path sets it from the response's backgroundTaskId or
// backgroundedByUser as before, and now also from run_in_background true in the
// call's own tool_input, so a launch whose response carries neither key is still
// a launch.
//
// Each case lands a failed go test, an edit of a test file, then the same command
// with run_in_background true and a response that holds no marker (vrCall with no
// bgTask). It reads two things, neither a stored key: the typed state of the gate
// that took the launch, and the pairs report.DetectTestBending finds, which the
// launch must not complete. The control is the same three steps with a foreground
// passing run in place of the launch, which must pair: without it a check that
// finds no pair would pass for nothing.
//
// Red first: with the guard of shape.go dropped and this row absent, the launch is
// a test run that ended ok, the gate reads it green and the pair is found.

// vrT87FailEditThen lands a failed go test ./..., an edit of a test file, then
// the call the case names, and returns the Stop's view and line, the run as read
// back, and the id of the last call.
func vrT87FailEditThen(t *testing.T, h vrHistory, last func(x *vrFx)) (verify.StopView, string, report.TestBending, string) {
	t.Helper()
	x := vrGoArranged(t, h)
	x.bashFail("s", vrGoCmd, vrGoFail)
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	last(x)
	id := fmt.Sprintf("toolu_%03d", x.uses)
	v, line := x.stop("s")
	run, err := digest.ReadRun(x.st, "s")
	if err != nil {
		t.Fatal(err)
	}
	return v, line, report.DetectTestBending(run, nil), id
}

// TestT87_AskedForLaunchWithNoMarkerNeverPairsAsAPass: the launch with no
// marker in its response reads Backgrounded with the reason background_launch, is
// no pair with the failed run, and its line never says the tests passed.
func TestT87_AskedForLaunchWithNoMarkerNeverPairsAsAPass(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, bending, id := vrT87FailEditThen(t, h, func(x *vrFx) {
			x.run("s", vrCall{tool: "Bash", input: map[string]any{"command": vrGoCmd, "run_in_background": true}})
		})
		t.Logf("gates: %s\nline:\n%s", vrGateWords(v), line)
		vrCallGatesAre(t, v, id, verify.Backgrounded, line, "an asked-for launch whose response has no marker")
		for _, g := range vrGatesOfCall(v, id) {
			if g.Reason != verify.BackgroundLaunch {
				t.Errorf("gate %s of the launch reads reason %q, want %q", g.Gate, g.Reason, verify.BackgroundLaunch)
			}
		}
		if n := len(bending.TestsOnlyThenGreen); n != 0 {
			t.Errorf("the launch completed %d tests-only-then-green pair(s): %+v; its ok is the launch's, not a run's", n, bending.TestsOnlyThenGreen)
		}
		if strings.Contains(line, "passed") {
			t.Errorf("the end line says passed over a launch that has not ended:\n%s", line)
		}
	})
}

// TestT87_ControlForegroundRunPairsAsAPass: the same three steps with a
// foreground passing go test in place of the launch. It must read green and
// complete the pair, or the row above would find no pair whatever the product does.
func TestT87_ControlForegroundRunPairsAsAPass(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		v, line, bending, id := vrT87FailEditThen(t, h, func(x *vrFx) {
			x.bash("s", vrGoCmd, vrGoPass)
		})
		t.Logf("gates: %s\nline:\n%s", vrGateWords(v), line)
		vrCallGatesAre(t, v, id, verify.Green, line, "the control, a foreground passing run")
		if n := len(bending.TestsOnlyThenGreen); n != 1 {
			t.Errorf("the control's foreground run completed %d pair(s), want 1: %+v", n, bending.TestsOnlyThenGreen)
		}
	})
}
