package hook

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The runner rows' own tests through the hook: a run of a runner whose output a
// tail keeps the last lines of, read by the row its output signs. Each test here
// is the end-to-end of one row of gateout's tables, and the fixtures it names are
// that row's recorded runs (gateout's testdata). It stands in a file of its own
// beside gateoutput_test.go, which is near Law 10's file limit.

// TestMO1_CtestIsReadThroughATail: ctest prints one summary for the run, so a
// run of `ctest 2>&1 | tail` is read from the lines the tail keeps as a bare
// `ctest` is (the lines are CMake 4.4.3's, as recorded under gateout's
// testdata/ctest). A pass is green from the output, a failure is red whether the
// tail kept the count line or only the failed block and the error line after it,
// and a run of no test, a run whose every test was skipped (the count line
// counts them and the block after it names them) and a run whose every test was
// disabled verified nothing and are absent. Break: drop the ctest row or its skip
// list, count a disabled test as a skipped one, or drop the failed block's
// heading or the error line from the fail lines.
func TestMO1_CtestIsReadThroughATail(t *testing.T) {
	const (
		project  = "Test project ~/b\n    Start 1: s1\n1/2 Test #1: s1 ...............................***Skipped   0.00 sec\n"
		passed   = "Test project ~/b\n    Start 1: ok1\n1/1 Test #1: ok1 ..............................   Passed    0.00 sec\n\n100% tests passed out of 1\n\nTotal Test time (real) =   0.00 sec\n"
		skipped  = project + "\n100% tests passed out of 2\n\nTotal Test time (real) =   0.00 sec\n\nThe following tests did not run:\n\t  1 - s1 (Skipped)\n\t  2 - s2 (Skipped)\n"
		both     = project + "\n100% tests passed out of 2\n\nTotal Test time (real) =   0.00 sec\n\nThe following tests did not run:\n\t  2 - s1 (Skipped)\n"
		failed   = "\n50% tests passed, 1 tests failed out of 2\n\nTotal Test time (real) =   0.00 sec\n\nThe following tests FAILED:\n\t  2 - bad (Failed)\nErrors while running CTest\n"
		cut      = "\nTotal Test time (real) =   0.00 sec\n\nThe following tests FAILED:\n\t  2 - bad (Failed)\nErrors while running CTest\n"
		none     = "Test project ~/b\nNo tests were found!!!\n"
		disabled = "Test project ~/b\n    Start 1: d1\n1/2 Test #1: d1 ...............................***Not Run (Disabled)   0.00 sec\nNo tests were found!!!\n"
		// unchecked is a word go1gFrom never returns: the case says nothing of
		// where the outcome came from.
		unchecked = "?"
	)
	for _, tc := range []struct {
		name, out, kind string
		state           verify.State
		reason          verify.Reason
		from            string
	}{
		{"passed", passed, "summary_pass", verify.Green, verify.OK, verify.OutcomeFromOutput},
		{"one passed beside one skipped", both, "summary_pass", verify.Green, verify.OK, verify.OutcomeFromOutput},
		{"failed", failed, "summary_fail", verify.Red, verify.FailedOutput, verify.OutcomeFromOutput},
		{"failed, the count line cut off", cut, "summary_fail", verify.Red, verify.FailedOutput, verify.OutcomeFromOutput},
		{"no test", none, "empty_run", verify.Absent, verify.EmptyRun, unchecked},
		{"every test skipped", skipped, "empty_run", verify.Absent, verify.EmptyRun, unchecked},
		{"every test disabled", disabled, "empty_run", verify.Absent, verify.EmptyRun, unchecked},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantGateOutput(t, go1Post(t, "PostToolUse", "ctest", streams(tc.out, "")), tc.kind, "ctest", "")
			g, x := go1gGate(t, "ctest 2>&1 | tail -15", tc.out)
			wantGateOutput(t, x, tc.kind, "ctest", "")
			if g.State != tc.state || g.Reason != tc.reason {
				t.Errorf("through a tail: gate %s %s, want %s %s", g.State, g.Reason, tc.state, tc.reason)
			}
			if from := go1gFrom(g); tc.from != unchecked && from != tc.from {
				t.Errorf("through a tail: outcome from %q, want %q", from, tc.from)
			}
		})
	}
}
