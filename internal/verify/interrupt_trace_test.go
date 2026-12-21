package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// traceRun is a go test run a signal ended whose output the hook kept as the
// trace of the stop: unread, the reason interrupt_trace, under go's word
// (gateout.InterruptTrace). It carries no exit code, as the failure event of
// an interrupt does.
func traceRun(seq int64) call {
	c := gateCall(seq, "go-test", store.ExecInterrupted)
	reason := "interrupt_trace"
	c.gateOutput = &store.GateOutput{Kind: outUnread, Parser: "go", Reason: &reason}
	return c
}

// interruptedWith is a go test run a signal ended whose output the hook kept
// as kind, with no reason.
func interruptedWith(seq int64, kind string) call {
	return withOutput(gateCall(seq, "go-test", store.ExecInterrupted), kind)
}

// TestT88_TheTraceOfAnInterruptionIsNotKnownAndSaysSo pins the gate row of
// ruling 158: a run whose last output is the trace of an interruption reads
// not known with the reason interrupt_trace, whatever came before it (a green
// run, an edit) and whether or not the call also carries an exit code, which the
// questioned row would otherwise read as outcome_unknown. The controls keep
// every neighbouring reading: an interrupted run that kept its failing summary
// is red by its output, one whose output was unread for another reason or kept
// none is not known by outcome_unknown, and a run that failed by its exit is
// red by it. Break: drop the row or its predicate, give it another reason, put it
// below the questioned row, or read it for any unread output.
func TestT88_TheTraceOfAnInterruptionIsNotKnownAndSaysSo(t *testing.T) {
	withCode := traceRun(1)
	withCode.exit = 130
	for _, tc := range []struct {
		name  string
		calls []call
		state State
		want  Reason
	}{
		{"the trace alone", []call{traceRun(1)}, Unknown, InterruptTrace},
		{"an edit, then the trace", []call{edit(1, "pkg/a.go"), traceRun(2)}, Unknown, InterruptTrace},
		{"a green run, an edit, then the trace", []call{gateCall(1, "go-test", store.ExecOK), edit(2, "pkg/a.go"), traceRun(3)}, Unknown, InterruptTrace},
		{"the trace on a call that carries an exit code", []call{withCode}, Unknown, InterruptTrace},
		{"control: an interrupted run that kept its failing summary", []call{interruptedWith(1, outSummaryFail)}, Red, FailedOutput},
		{"control: an interrupted run whose output was unread for another reason", []call{interruptedWith(1, outUnread)}, Unknown, OutcomeUnknown},
		{"control: an interrupted run that kept no output", []call{gateCall(1, "go-test", store.ExecInterrupted)}, Unknown, OutcomeUnknown},
		{"control: a failed run over a failing summary", []call{withOutput(gateCall(1, "go-test", store.ExecFailed), outSummaryFail)}, Red, FailedExit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantState(t, one(t, statesAt(t, int64(2*len(tc.calls)), tc.calls...)), tc.state, tc.want)
		})
	}
}

// TestT88_AGreenRunAfterTheTraceIsGreen: the trace is the gate's last run only
// until the next run, as any read is. A passing run after it, with no write
// between, reads green with the reason ok: the row reads the last run's output
// and keeps nothing of an earlier one.
func TestT88_AGreenRunAfterTheTraceIsGreen(t *testing.T) {
	wantState(t, one(t, statesAt(t, 4, traceRun(1), gateCall(2, "go-test", store.ExecOK))), Green, OK)
}
