package hook

import "testing"

// What a script's output holds where a go run inside it passed or failed, as
// TestWR1_AWrapperCallKeepsOnlyARunnersRead reads them: a wrapper's output is
// kept only where a runner signed it.
const (
	launchLimitPass = "ok  \tm\t0.004s\n"
	launchLimitFail = "--- FAIL: TestA (0.00s)\nFAIL\nFAIL\tm\t0.004s\nFAIL\n"
)

// TestLL1_ALaunchBehindALimitThatMayHaveFiredIsNotAPass: `timeout 60
// ./run-tests.sh | tail -20` ends 0 whether the script passed or the limit cut
// it, and the pass the output reads may be the part of the run the limit let
// through. Where the call lasted until the limit, or its length is not known,
// the wrapper's pass is kept as no_summary under the runner's word with no
// counts (rules version 29, part C). Where the line ends with the launch, its
// status is the line's and a success is its 0: the pass stands. The rows are
// the edges of the call's length, the shapes of a line that ends with the
// launch and that do not, the controls (no limit, a zero limit, a failing
// read) and the printed failing status, which says more than the limit does.
// Break: ask nothing of the launch's limit, or ask it of a line that ends with
// the launch, read the pass of a line with no limit as limited, put the case
// before the printed status, and a row turns.
func TestLL1_ALaunchBehindALimitThatMayHaveFiredIsNotAPass(t *testing.T) {
	const unknown = -1
	const refused, kept = "no_summary", "summary_pass"
	for _, tc := range []struct {
		name, cmd, out string
		ms             int
		kind           string
	}{
		{"the call outlasted the limit", `timeout 1 ./run-tests.sh | tail -20`, launchLimitPass, 1500, refused},
		{"the call was shorter than the limit", `timeout 1 ./run-tests.sh | tail -20`, launchLimitPass, 300, kept},
		{"the call's length is not known", `timeout 1 ./run-tests.sh | tail -20`, launchLimitPass, unknown, refused},
		{"a zero length is no measurement", `timeout 1 ./run-tests.sh | tail -20`, launchLimitPass, 0, refused},
		{"an and, whose last item is another command", `timeout 60 ./run-tests.sh && ./deploy.sh`, launchLimitPass, 70000, refused},
		{"a quoted duration is a limit", `timeout "1" ./run-tests.sh | tail`, launchLimitPass, 1500, refused},
		{"a shell and its script, behind a pipe", `timeout 1 bash scripts/test.sh | tail`, launchLimitPass, 1500, refused},
		{"time after timeout, behind a pipe", `timeout 1 time ./run-tests.sh | tail`, launchLimitPass, 1500, refused},

		// The line ends with the launch: a success is the launch's own 0, and a
		// limit that fired would have ended the call 124.
		{"no pipe, the launch is the line", `timeout 1 ./run-tests.sh`, launchLimitPass, 1500, kept},
		{"after another command", `sleep 2; timeout 1 ./run-tests.sh`, launchLimitPass, 3000, kept},
		{"after an and", `./setup.sh && timeout 1 ./run-tests.sh`, launchLimitPass, 1500, kept},

		// Controls: no limit on the line, a zero limit, a failing read.
		{"no limit on the line", `./run-tests.sh | tail`, launchLimitPass, 600000, kept},
		{"timeout 0 is no limit", `timeout 0 ./run-tests.sh | tail`, launchLimitPass, 600000, kept},
		{"a failing read is left as it is", `timeout 1 ./run-tests.sh | tail`, launchLimitFail, 1500, "summary_fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := limitPost(t, tc.cmd, tc.out, tc.ms)
			wantGateOutput(t, x, tc.kind, "go", "")
			if tc.kind == refused && x.GateCounts != nil {
				t.Errorf("gate_counts %+v on a refused read, want none", *x.GateCounts)
			}
		})
	}
}

// TestLL1_ABackgroundedLaunchKeepsNoRead: a wrapper's call in the background
// answers with the launch and not the script's end, so no runner's words are
// kept from it, a pass or a failure, whether the agent asked for the
// background or the harness moved the call there: a kept pass would bind a
// gate to a run that had not ended. The control is the same line and output in
// the foreground, which keeps its read. Break: drop the background test of the
// wrapper's branch, and every row keeps one.
func TestLL1_ABackgroundedLaunchKeepsNoRead(t *testing.T) {
	const cmd = `./run-tests.sh`
	for _, tc := range []struct{ name, out, kind string }{
		{"a pass", launchLimitPass, "summary_pass"},
		{"a failure", launchLimitFail, "summary_fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantGateOutput(t, limitPost(t, cmd, tc.out, 1500), tc.kind, "go", "")

			asked, moved := streams(tc.out, ""), streams(tc.out, "")
			asked["tool_input"] = map[string]any{"command": cmd, "run_in_background": true}
			moved["tool_response"].(map[string]any)["backgroundTaskId"] = "b1"
			for form, extra := range map[string]map[string]any{"asked": asked, "moved": moved} {
				extra["duration_ms"] = 1500
				x := go1Post(t, "PostToolUse", cmd, extra)
				if !x.Backgrounded {
					t.Fatalf("%s: the call was not recorded as backgrounded", form)
				}
				if x.GateOutput != nil || x.GateCounts != nil {
					t.Errorf("%s: gate_output %+v, want none", form, x.GateOutput)
				}
			}
		})
	}
}

// TestLL1_APrintedFailingStatusSaysMoreThanTheLimit: a line that ran its launch
// behind a limit and then printed the launch's exit status, not 0 (`timeout 60
// ./run-tests.sh; echo "EXIT: $?"` that printed EXIT: 1), is kept unread under
// pass_and_printed_fail, the word that names the printed status, and not
// under the limit's no_summary, even where the call lasted past the limit. The
// control is the same line with no limit. Break: put the limit's case before
// the printed status, and the first row reads no_summary.
func TestLL1_APrintedFailingStatusSaysMoreThanTheLimit(t *testing.T) {
	for _, tc := range []struct {
		name, cmd string
	}{
		{"behind a limit", `timeout 60 ./run-tests.sh; echo "EXIT: $?"`},
		{"with no limit", `./run-tests.sh; echo "EXIT: $?"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := limitPost(t, tc.cmd, launchLimitPass+"EXIT: 1\n", 70000)
			wantGateOutput(t, x, "unread", "go", "pass_and_printed_fail")
		})
	}
}
