package hook

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
)

// What a delegate's output holds of the runs it started: pytest's summary, and
// the command line and package lines of a go run a build target shows.
const (
	a2PytestPass = "...\n3 passed in 0.12s\n"
	a2TargetPass = "go test ./...\n" + limitPass
)

// TestTL29_ADelegatesPassIsRefusedWhereALimitMayHaveFired: `timeout 60 npm test
// 2>&1 | tail` ends 0 whether the script finished or the limit cut it after
// pytest printed its pass, and npm prints nothing of a step it was cut in. So
// on a line that names a delegate the pass of any runner, not only a per-unit
// one, is kept as no_summary where the call lasted until the limit or its
// length is not known (rules version 29). The rows are the three edges of the
// call's length, a test target and a build target, and the controls: a line
// with no limit, and a runner of its own whose summary is the run's (pytest).
// Break: ask only per-unit runners, and the delegate's pass is kept.
func TestTL29_ADelegatesPassIsRefusedWhereALimitMayHaveFired(t *testing.T) {
	const unknown = -1
	const refused, kept = "no_summary", "summary_pass"
	for _, tc := range []struct {
		name, cmd, out string
		ms             int
		kind, parser   string
	}{
		{"npm test, the call outlasted the limit", `timeout 1 npm test 2>&1 | tail -5`, a2PytestPass, 2000, refused, "pytest"},
		{"npm test, the call was shorter", `timeout 1 npm test 2>&1 | tail -5`, a2PytestPass, 300, kept, "pytest"},
		{"npm test, the call's length is not known", `timeout 1 npm test 2>&1 | tail -5`, a2PytestPass, unknown, refused, "pytest"},
		{"npm test, no limit on the line", `npm test 2>&1 | tail -5`, a2PytestPass, 600000, kept, "pytest"},
		{"make test, the call outlasted the limit", `timeout 1 make test 2>&1 | tail -5`, a2PytestPass, 2000, refused, "pytest"},
		{"make check, the call outlasted the limit", `timeout 1 make check 2>&1 | tail -5`, a2TargetPass, 2000, refused, "go"},
		{"make check, the call was shorter", `timeout 1 make check 2>&1 | tail -5`, a2TargetPass, 300, kept, "go"},
		{"make check, no limit on the line", `make check 2>&1 | tail -5`, a2TargetPass, 600000, kept, "go"},
		{"pytest's own summary is the run's", `timeout 1 pytest -q | tail -5`, a2PytestPass, 2000, kept, "pytest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := limitPost(t, tc.cmd, tc.out, tc.ms)
			wantGateOutput(t, x, tc.kind, tc.parser, "")
			if tc.kind == refused && x.GateCounts != nil {
				t.Errorf("gate_counts %+v on a refused read, want none", *x.GateCounts)
			}
		})
	}
}

// TestTL29_ABuildTargetThatFailedAfterItsTestsIsNoPass: a build target
// (`make check 2>&1 | tail`) is read for a runner's lines only, as a wrapper's
// output is, and its own marker is no runner's. A target that ran its tests
// and then failed behind a pipe, the call ending with tail's 0, read as the
// tests' pass. The delegate's own read counts the marker too, and a pass
// stands only where that read is a pass (rules version 29). The rows are
// make's marker, a sub-make's, npm's, yarn's and pnpm's; the control a step
// make ignored (`Error 1 (ignored)`, which carries no `***`), a clean run, and
// the same output on a line that hid no status, which is not asked. Break:
// widen make's marker to match the ignored line, and its row turns refused;
// drop the second read, and every marker row is kept as a pass.
func TestTL29_ABuildTargetThatFailedAfterItsTestsIsNoPass(t *testing.T) {
	const refused, kept = "no_summary", "summary_pass"
	for _, tc := range []struct{ name, cmd, out, kind string }{
		{"a clean run", `make check 2>&1 | tail -20`, a2TargetPass, kept},
		{"make's marker after the pass", `make check 2>&1 | tail -20`, a2TargetPass + "make: *** [check] Error 1\n", refused},
		{"a sub-make's marker", `make check 2>&1 | tail -20`, a2TargetPass + "make[1]: *** [check] Error 2\n", refused},
		{"a step make ignored", `make check 2>&1 | tail -20`, a2TargetPass + "make: [check] Error 1 (ignored)\n", kept},
		{"npm's marker", `npm run build 2>&1 | tail -20`, a2TargetPass + "npm ERR! code ELIFECYCLE\n", refused},
		{"yarn's marker", `yarn run build 2>&1 | tail -20`, a2TargetPass + "error Command failed with exit code 1.\n", refused},
		{"pnpm's marker", `pnpm run build 2>&1 | tail -20`, a2TargetPass + "ERR_PNPM_RECURSIVE_RUN_FIRST_FAIL\n", refused},
		{"the same output, the status not hidden", `make check`, a2TargetPass + "make: *** [check] Error 1\n", kept},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := limitPost(t, tc.cmd, tc.out, 300)
			wantGateOutput(t, x, tc.kind, "go", "")
			if tc.kind == refused && x.GateCounts != nil {
				t.Errorf("gate_counts %+v on a refused read, want none", *x.GateCounts)
			}
		})
	}
}

// TestTL29_APrintedZeroAfterARefusedTargetReplacesTheRefusal: keepsRead keeps
// only a read that states an outcome, so the status a line printed after the
// pipe (`echo "EXIT: ${PIPESTATUS[0]}"`) replaces a refused read, as it
// replaces any read that states none. The target's printed 0 counts for the
// build line and binds no test gate: an under-claim, and the one this row
// pins. Break: keep a refused read over a printed 0, and gate_output stays
// no_summary.
func TestTL29_APrintedZeroAfterARefusedTargetReplacesTheRefusal(t *testing.T) {
	const cmd = `make check 2>&1 | tail -20; echo "EXIT: ${PIPESTATUS[0]}"`
	x := limitPost(t, cmd, a2TargetPass+"make: *** [check] Error 1\nEXIT: 0\n", 300)
	wantGateOutput(t, x, gateout.KindPrintedPass, gateout.ParserExitStatus, "")
}

// TestTL29_TheDelegateReadIsNoPassWhereItDidNotHappen: the second read shares
// the first one's budget and can come back unread, and a pass may not rest on
// a read that did not happen. The clock reads the deadline itself, which is
// inside the budget, and a nanosecond past it, which is not; the marker row
// and the row with no runner's line are the reads that happened and are no
// pass. Break: take any kind but summary_fail for a pass, or give the read
// more time than the budget, and the read past the budget is a pass.
func TestTL29_TheDelegateReadIsNoPassWhereItDidNotHappen(t *testing.T) {
	deadline := time.Now()
	for _, tc := range []struct {
		name, out string
		past      time.Duration
		want      bool
	}{
		{"a clean pass, at the budget", a2TargetPass, 0, true},
		{"a clean pass, a nanosecond past the budget", a2TargetPass, time.Nanosecond, false},
		{"the target's marker, at the budget", a2TargetPass + "make: *** [check] Error 1\n", 0, false},
		{"no runner's line, at the budget", "gofmt -l .\n", 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{"tool_name": "Bash", "tool_response": map[string]any{"stdout": tc.out}})
			if err != nil {
				t.Fatal(err)
			}
			in, err := hookio.Intake(strings.NewReader(string(raw)))
			if err != nil {
				t.Fatal(err)
			}
			now := func() time.Time { return deadline.Add(tc.past) }
			if got := delegateReadsPass(in, false, "make", deadline, now); got != tc.want {
				t.Errorf("delegateReadsPass = %t, want %t", got, tc.want)
			}
		})
	}
}
