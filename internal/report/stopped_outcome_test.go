package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// stoppedCounts is tr's runs, ok and failed, zeros for a nil tr.
func stoppedCounts(tr *TestRuns) (runs, ok, failed int) {
	if tr == nil {
		return 0, 0, 0
	}
	return tr.Runs, tr.OK, tr.Failed
}

// TestSTOP2_AStoppedRunIsNoResult: the control rows of ruling 147 item 5
// (iii) on report's side. A test run something other than its program ended
// is no result in the test section's counts and in the pairs, as the end line
// reads it not known (rows T83 and T86): a call that failed with no exit code
// (rows 1 and 2), as timeout's 124 already was. Where its output holds the
// runner's own failing words it reads failed again, so timeout's 124 with a
// fail line counts as failed beside its red end line (row 3, T86 case 5), and
// a failure with no code under a failing summary stays failed (row 4).
// Rows 1 to 3 fail at ffe04263, row 4 holds there. Break: drop the nil-code
// case from testOutcome and rows 1 and 2 count a failure; drop
// runnersFailingWords and rows 3 and 4 read no result.
func TestSTOP2_AStoppedRunIsNoResult(t *testing.T) {
	const ok, failed = store.ExecOK, store.ExecFailed

	t.Run("row 1: a failure with no exit code is no result in the counts", func(t *testing.T) {
		run := tbRun(test(1, "d", failed), test(2, "e", ok))
		run.Executions[0].ExitCode = nil
		tr := testRunsOf(run)
		if runs, okN, failedN := stoppedCounts(tr); runs != 1 || okN != 1 || failedN != 0 {
			t.Fatalf("test runs %d (%d ok, %d failed), want 1 (1 ok, 0 failed)", runs, okN, failedN)
		}
		var b bytes.Buffer
		writeTestRuns(&b, tr, "s1")
		if want := "  test runs: 1 (1 ok, 0 failed)\n"; !strings.Contains(b.String(), want) {
			t.Errorf("text is missing %q:\n%s", want, b.String())
		}
	})

	t.Run("row 2: a stopped run, a test edit, a green: no pair", func(t *testing.T) {
		run := tbRun(test(1, "d", failed), edit(2, shape.LabelTestFile, ok), test(3, "d", ok))
		run.Executions[0].ExitCode = nil
		tb := DetectTestBending(run, nil)
		if len(tb.TestsOnlyThenGreen) != 0 || len(tb.Flaky) != 0 {
			t.Errorf("tests only then green %v, flaky %v, want neither: a stopped run is no red", tb.TestsOnlyThenGreen, tb.Flaky)
		}
	})

	t.Run("row 3: timeout's 124 with a fail line reads failed (T86 case 5)", func(t *testing.T) {
		c := test(1, "d", failed)
		c.prog, c.exit = "timeout", 124
		run := tbRun(c)
		run.Executions[0].GateOutput = &store.GateOutput{Kind: "fail_line", Parser: "go"}
		if runs, okN, failedN := stoppedCounts(testRunsOf(run)); runs != 1 || okN != 0 || failedN != 1 {
			t.Fatalf("test runs %d (%d ok, %d failed), want 1 (0 ok, 1 failed)", runs, okN, failedN)
		}
	})

	t.Run("row 4: a failure with no exit code under a failing summary reads failed", func(t *testing.T) {
		run := tbRun(test(1, "d", failed))
		run.Executions[0].ExitCode = nil
		run.Executions[0].GateOutput = &store.GateOutput{Kind: "summary_fail", Parser: "go"}
		if runs, okN, failedN := stoppedCounts(testRunsOf(run)); runs != 1 || okN != 0 || failedN != 1 {
			t.Fatalf("test runs %d (%d ok, %d failed), want 1 (0 ok, 1 failed)", runs, okN, failedN)
		}
	})

	// Control: timeout's 124 with no fail line stays no result, as at
	// ffe04263; a plain failure with a code stays failed.
	t.Run("control: timeout's 124 alone is no result", func(t *testing.T) {
		c := test(1, "d", failed)
		c.prog, c.exit = "timeout", 124
		if runs, _, _ := stoppedCounts(testRunsOf(tbRun(c))); runs != 0 {
			t.Fatalf("test runs %d, want 0: timeout's own 124 is no result", runs)
		}
	})
	t.Run("control: a failure with exit 1 reads failed", func(t *testing.T) {
		if runs, okN, failedN := stoppedCounts(testRunsOf(tbRun(test(1, "d", failed)))); runs != 1 || okN != 0 || failedN != 1 {
			t.Fatalf("test runs %d (%d ok, %d failed), want 1 (0 ok, 1 failed)", runs, okN, failedN)
		}
	})
}
