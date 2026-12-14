package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestR8485_TheValueAndTheRowThatReadsIt pins the shared value of rulings 84
// and 85 (ruling 98) and the gate row above lastFailed that reads it. A run
// failed by its exit under the runner's own pass word, and a test-kind line's
// run whose read output names no run, read Unknown with the outcome-unknown
// reason. A delegate's line, a build-kind line, a failing summary, an unread
// output and a run with no output keep red: the last two are the commit's
// stated limits. A run that ended ok states no failure.
func TestR8485_TheValueAndTheRowThatReadsIt(t *testing.T) {
	one := 1
	cases := []struct {
		name, runKind, program, outcome, output string
		want                                    RunResult
		state                                   State
	}{
		{"go-test-then-diff-under-a-pass-summary", kindTest, "go", store.ExecFailed, outSummaryPass, ResultPassWord, Unknown},
		{"a-printed-pass-under-a-failed-exit", kindTest, "go", store.ExecFailed, outPrintedPass, ResultPassWord, Unknown},
		{"lint-ahead-of-go-test-names-no-run", kindTest, "golangci-lint", store.ExecFailed, outNoSummary, ResultNoRun, Unknown},
		{"a-delegate-line-names-no-run-and-keeps-red", kindTest, "make", store.ExecFailed, outNoSummary, ResultFailed, Red},
		{"a-build-line-names-no-run-and-keeps-red", kindBuild, "go", store.ExecFailed, outNoSummary, ResultFailed, Red},
		{"a-failing-summary-keeps-red", kindTest, "go", store.ExecFailed, outSummaryFail, ResultFailed, Red},
		{"an-unread-output-keeps-red", kindTest, "go", store.ExecFailed, outUnread, ResultFailed, Red},
		{"no-gate-output-keeps-red", kindTest, "go", store.ExecFailed, "", ResultFailed, Red},
		{"an-ok-run-states-no-failure", kindTest, "go", store.ExecOK, outSummaryPass, ResultNone, Green},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := gateRun{Seq: 1, ExecSeq: ptr(int64(1)), Kind: c.runKind, Program: c.program, Outcome: c.outcome}
			if c.outcome == store.ExecFailed {
				r.ExitCode = &one
			}
			if c.output != "" {
				r.Output = &store.GateOutput{Kind: c.output}
			}
			if got := resultOf(&r); got != c.want {
				t.Errorf("resultOf = %d, want %d", got, c.want)
			}
			f := fam{last: &r}
			for _, row := range gateTable {
				if row.when(&f) {
					if row.state != c.state || c.state == Unknown && row.reason(&f) != OutcomeUnknown {
						t.Errorf("first row reads %s %s, want %s", row.state, row.reason(&f), c.state)
					}
					return
				}
			}
			t.Fatal("no row matched")
		})
	}
}
