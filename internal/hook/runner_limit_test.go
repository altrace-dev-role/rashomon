package hook

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// limitPass is what a per-unit runner prints for the units it finished: a
// line for each package, and no line for the run.
const limitPass = "ok  \texample.com/app/a\t0.123s\nok  \texample.com/app/b\t0.221s\n"

// limitPost lands the post of a Bash call that printed out and took ms
// milliseconds, or whose length is not known where ms is negative.
func limitPost(t *testing.T, cmd, out string, ms int) store.Execution {
	t.Helper()
	extra := streams(out, "")
	if ms >= 0 {
		extra["duration_ms"] = ms
	}
	return go1Post(t, "PostToolUse", cmd, extra)
}

func limitDeref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// TestTL29_ALimitThatMayHaveFiredIsNotAPass: `timeout 60 go test ./... | tail`
// ends 0 whether the tests passed or the limit cut them, and a per-unit
// runner cut half way has printed "ok" for the units it finished. Where the
// call lasted until the limit, or its length is not known, the pass is kept as
// no_summary under the runner's word with no counts (rules version 29). Each
// row pins one edge of the rule. Break: compare the other way round, read a
// call with no length as short, take the larger of two limits, read a zero as
// a limit, or a unit wrong, and one row turns.
func TestTL29_ALimitThatMayHaveFiredIsNotAPass(t *testing.T) {
	const unknown = -1
	const refused, kept = "no_summary", "summary_pass"
	for _, tc := range []struct {
		name, cmd string
		ms        int
		kind      string
	}{
		{"the call outlasted the limit", `timeout 1 go test ./... | tail -20`, 1500, refused},
		{"the call was shorter than the limit", `timeout 1 go test ./... | tail -20`, 300, kept},
		{"the call's length is not known", `timeout 1 go test ./... | tail -20`, unknown, refused},
		{"a zero length is no measurement", `timeout 1 go test ./... | tail -20`, 0, refused},
		{"the call equals the limit", `timeout 2 go test ./... | tail`, 2000, refused},
		{"a call the margin under the limit", `timeout 2 go test ./... | tail`, 1994, refused},
		{"a call past the margin under the limit", `timeout 2 go test ./... | tail`, 1993, kept},
		{"timeout 0 is no limit", `timeout 0 go test ./... | tail`, 600000, kept},
		{"timeout 0s is no limit", `timeout 0s go test ./... | tail`, 600000, kept},
		{"timeout 0.0 is no limit", `timeout 0.0 go test ./... | tail`, 600000, kept},
		{"minutes, outlasted", `timeout 1m go test ./... | tail`, 61000, refused},
		{"minutes, short", `timeout 1m go test ./... | tail`, 59000, kept},
		{"hours, outlasted", `timeout 1h go test ./... | tail`, 3600000, refused},
		{"hours, short", `timeout 1h go test ./... | tail`, 3599000, kept},
		{"days, outlasted", `timeout 1d go test ./... | tail`, 86400000, refused},
		{"days, short", `timeout 1d go test ./... | tail`, 86399000, kept},
		{"the smaller of two limits decides", `timeout 600 go test ./... | tail -5; timeout 5 go test ./... | tail -5`, 10000, refused},
		{"no limit on the line", `go test ./... | tail -20`, 600000, kept},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := limitPost(t, tc.cmd, limitPass, tc.ms)
			wantGateOutput(t, x, tc.kind, "go", "")
			if tc.kind == refused && x.GateCounts != nil {
				t.Errorf("gate_counts %+v on a refused read, want none", *x.GateCounts)
			}
		})
	}
}

// TestTL29_APytestRunIsNotPerUnit: pytest prints one summary for the run, so
// a summary on a call that outlasted its limit is the run's own. The rule is
// for a runner that prints a result for each unit (gateout.PerUnit). Break:
// drop the per-unit test, and this read is refused.
func TestTL29_APytestRunIsNotPerUnit(t *testing.T) {
	x := limitPost(t, `timeout 1 pytest -q | tail -5`, "...\n3 passed in 0.12s\n", 2000)
	wantGateOutput(t, x, "summary_pass", "pytest", "")
}

// TestTL29_AStatusPrintedAfterTheCutReplacesTheRefusal: the refusal is kept
// as a read that states no outcome, so a status the line printed after the
// pipe replaces it: a printed 0 says the runner ended 0, so the limit did not
// fire, and a printed failure says it failed. Break: put the refusal after the
// printed block, and the printed pass is overwritten by the refusal.
func TestTL29_AStatusPrintedAfterTheCutReplacesTheRefusal(t *testing.T) {
	const cmd = `timeout 1 go test ./... | tail -5; echo "EXIT: ${PIPESTATUS[0]}"`
	for _, tc := range []struct{ out, kind string }{
		{limitPass + "EXIT: 0\n", "printed_pass"},
		{limitPass + "EXIT: 124\n", "printed_fail"},
	} {
		x := limitPost(t, cmd, tc.out, 2000)
		if x.GateOutput == nil || x.GateOutput.Kind != tc.kind {
			t.Errorf("gate_output %v on a printed status, want %s", x.GateOutput, tc.kind)
		}
	}
}

// TestTL29_TheRefusedReadIsStillAHiddenRun: the refusal does not ask whether
// the runner was found (shape.NotRun), and its lines, which are passing
// lines, can never read as a runner the shell did not find. The refused call
// keeps its runner and its masked status. The control prints the true line,
// which a runner that was not found prints, and the call is kept as one that
// names no runner: it fails by its own message if the not-run read is lost.
func TestTL29_TheRefusedReadIsStillAHiddenRun(t *testing.T) {
	const cmd = `timeout 1 go test ./... | tail -20`
	x := limitPost(t, cmd, limitPass, 2000)
	wantGateOutput(t, x, "no_summary", "go", "")
	if x.StatusMasked == nil || *x.StatusMasked != shape.MaskedTest || x.RunnerName == nil {
		t.Errorf("status_masked %s, runner_name %s on a refused read, want test and a runner", limitDeref(x.StatusMasked), limitDeref(x.RunnerName))
	}
	x = limitPost(t, cmd, "zsh:1: command not found: go\n", 2000)
	if x.StatusMasked == nil || *x.StatusMasked != shape.MaskedNone || x.RunnerName != nil || x.GateOutput != nil {
		t.Errorf("a runner the shell did not find: status_masked %s, runner_name %s, gate_output %v, want none, no runner and no read",
			limitDeref(x.StatusMasked), limitDeref(x.RunnerName), x.GateOutput)
	}
}
