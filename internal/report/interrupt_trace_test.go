package report

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/gateout"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// t88Read is the gate_output of a record: kind under parser go, and the reason
// of an unread one.
func t88Read(kind, reason string) *store.GateOutput {
	g := &store.GateOutput{Kind: kind, Parser: "go"}
	if reason != "" {
		g.Reason = &reason
	}
	return g
}

// t88Call is one call of TestT88_ReportCountsAnInterruptedSummaryAsAFailedRun:
// a plain go test run, or a wrapper run (a script that launches the tests),
// ended as outcome, backgrounded or not, whose record holds read.
type t88Call struct {
	wrapper bool
	outcome string
	bg      bool
	read    *store.GateOutput
}

// t88Run builds the session of one call from tbRun, as rh6Wrapped builds a
// wrapped one: Launch set on the declaration, and the program a shell.
func t88Run(c t88Call) *store.Run {
	tc := tbCall{seq: 1, tool: "Bash", verb: shape.VerbTest, digest: "d", outcome: c.outcome, bg: c.bg}
	if c.wrapper {
		tc.verb, tc.prog = shape.VerbExecute, "bash"
	}
	run := tbRun(tc)
	if c.wrapper {
		run.Declarations[0].Launch = true
	}
	run.Executions[0].GateOutput = c.read
	return run
}

// TestT88_ReportCountsAnInterruptedSummaryAsAFailedRun (row T88, ruling 153
// item 4): the test-run count of a call a signal ended. The hook keeps a
// runner's failing summary on an interrupted call only where the run printed a
// verdict (a go test whose text is a trace and a package FAIL line is kept
// unread, under interrupt_trace), so a kept summary_fail on an interrupted
// record is a run that finished red and was then interrupted: it counts as
// failed, in a wrapper's run (Wrapped) and in a plain one. Every other read on
// an interrupted call, and a call with none, stays out of the count, as does
// an interrupted call that is also backgrounded: its record says the launch,
// not a run. The call's word for the timeline stays interrupted throughout.
// Break: drop the interrupted branch of testOutcome (T88_interrupt-trace.py, "an
// interrupted failing summary is no failed run") and the summary_fail rows count
// no run.
func TestT88_ReportCountsAnInterruptedSummaryAsAFailedRun(t *testing.T) {
	const ok, failed, interrupted = store.ExecOK, store.ExecFailed, store.ExecInterrupted
	trace := t88Read("unread", gateout.ReasonInterruptTrace)
	for _, tc := range []struct {
		name                      string
		call                      t88Call
		runs, ok, failed, wrapped int
		timeline                  string
		why                       string
	}{
		{name: "wrapper, interrupted, failing summary",
			call: t88Call{wrapper: true, outcome: interrupted, read: t88Read("summary_fail", "")},
			runs: 1, failed: 1, wrapped: 1, timeline: interrupted},
		{name: "plain run, interrupted, failing summary",
			call: t88Call{outcome: interrupted, read: t88Read("summary_fail", "")},
			runs: 1, failed: 1, timeline: interrupted},
		{name: "wrapper, interrupted, only a fail line",
			call:     t88Call{wrapper: true, outcome: interrupted, read: t88Read("fail_line", "")},
			timeline: interrupted, why: "a fail line is no verdict (case 5)"},
		{name: "plain run, interrupted, only a fail line",
			call:     t88Call{outcome: interrupted, read: t88Read("fail_line", "")},
			timeline: interrupted},
		{name: "wrapper, interrupted, passing summary",
			call:     t88Call{wrapper: true, outcome: interrupted, read: t88Read("summary_pass", "")},
			timeline: interrupted},
		{name: "plain run, interrupted, passing summary",
			call:     t88Call{outcome: interrupted, read: t88Read("summary_pass", "")},
			timeline: interrupted},
		{name: "wrapper, interrupted, the trace kept unread",
			call:     t88Call{wrapper: true, outcome: interrupted, read: trace},
			timeline: interrupted, why: "the read the hook keeps for a trace is no run's"},
		{name: "plain run, interrupted, the trace kept unread",
			call:     t88Call{outcome: interrupted, read: trace},
			timeline: interrupted},
		{name: "wrapper, interrupted, no read at all",
			call:     t88Call{wrapper: true, outcome: interrupted},
			timeline: interrupted},
		{name: "plain run, interrupted, no read at all",
			call:     t88Call{outcome: interrupted},
			timeline: interrupted},
		{name: "wrapper, interrupted and backgrounded, failing summary",
			call:     t88Call{wrapper: true, outcome: interrupted, bg: true, read: t88Read("summary_fail", "")},
			timeline: LinkOutcomeBackgrounded, why: "the record says the launch, which is no run"},
		{name: "plain run, interrupted and backgrounded, failing summary",
			call:     t88Call{outcome: interrupted, bg: true, read: t88Read("summary_fail", "")},
			timeline: LinkOutcomeBackgrounded},
		// The controls: the branch is for an interrupted call and no other.
		{name: "control: wrapper, failed, failing summary",
			call: t88Call{wrapper: true, outcome: failed, read: t88Read("summary_fail", "")},
			runs: 1, failed: 1, wrapped: 1, timeline: failed},
		{name: "control: wrapper, ok, failing summary",
			call: t88Call{wrapper: true, outcome: ok, read: t88Read("summary_fail", "")},
			runs: 1, failed: 1, wrapped: 1, timeline: ok,
			why: "countWrapped counts a wrapper by its summary, whatever the call's exit"},
		{name: "control: plain run, ok, failing summary",
			call: t88Call{outcome: ok, read: t88Read("summary_fail", "")},
			runs: 1, ok: 1, timeline: ok,
			why: "a plain run is counted by the call's own status, not by a summary it printed"},
		{name: "control: plain run, failed, failing summary",
			call: t88Call{outcome: failed, read: t88Read("summary_fail", "")},
			runs: 1, failed: 1, timeline: failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := t88Run(tc.call)
			executed := executionsByID(run)
			tr := testRunsOf(run)
			if tr == nil {
				t.Fatalf("no test runs were built from the session")
			}
			if tr.Runs != tc.runs || tr.OK != tc.ok || tr.Failed != tc.failed || tr.Wrapped != tc.wrapped {
				t.Errorf("test runs = %d (%d ok, %d failed, %d wrapped), want %d (%d, %d, %d)%s",
					tr.Runs, tr.OK, tr.Failed, tr.Wrapped, tc.runs, tc.ok, tc.failed, tc.wrapped, whyNote(tc.why))
			}
			// The word for the call on the timeline is the call's own and does
			// not change with the count.
			d := run.Declarations[0]
			rec := outcomeRecord(executed[d.ToolUseID])
			if got := timelineOutcome(d.ToolUseID, rec, executed, nil); got != tc.timeline {
				t.Errorf("timeline outcome = %q, want %q%s", got, tc.timeline, whyNote(tc.why))
			}
		})
	}
}

// TestT88_TestOutcomeReadsOnlyAnInterruptedSummaryAsFailed: testOutcome's
// word for each outcome beside a kept failing summary, so the one branch row
// T88 adds is read alone. An interrupted call is failed under a failing
// summary and no other read; a failed one stays failed; an ok one stays ok;
// a backgrounded one stays the launch. Break: widen the branch to any kind
// (T88_interrupt-trace.py, "any interrupted read is a failed run") and the
// fail_line row reads failed.
func TestT88_TestOutcomeReadsOnlyAnInterruptedSummaryAsFailed(t *testing.T) {
	const ok, failed, interrupted = store.ExecOK, store.ExecFailed, store.ExecInterrupted
	for _, tc := range []struct {
		name string
		call t88Call
		want string
	}{
		{"interrupted, failing summary", t88Call{outcome: interrupted, read: t88Read("summary_fail", "")}, failed},
		{"interrupted, fail line", t88Call{outcome: interrupted, read: t88Read("fail_line", "")}, interrupted},
		{"interrupted, passing summary", t88Call{outcome: interrupted, read: t88Read("summary_pass", "")}, interrupted},
		{"interrupted, empty run", t88Call{outcome: interrupted, read: t88Read("empty_run", "")}, interrupted},
		{"interrupted, the trace", t88Call{outcome: interrupted, read: t88Read("unread", gateout.ReasonInterruptTrace)}, interrupted},
		{"interrupted, no read", t88Call{outcome: interrupted}, interrupted},
		{"interrupted and backgrounded, failing summary", t88Call{outcome: interrupted, bg: true, read: t88Read("summary_fail", "")}, LinkOutcomeBackgrounded},
		{"ok, failing summary", t88Call{outcome: ok, read: t88Read("summary_fail", "")}, ok},
		{"failed, failing summary", t88Call{outcome: failed, read: t88Read("summary_fail", "")}, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := t88Run(tc.call)
			if got := testOutcome(run.Declarations[0], executionsByID(run), nil); got != tc.want {
				t.Errorf("testOutcome = %q, want %q", got, tc.want)
			}
		})
	}
}
