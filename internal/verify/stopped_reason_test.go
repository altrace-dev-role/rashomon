package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestT86Case5_AStoppedRunIsRedOnlyByTheRunnersOwnWords pins the reason word of
// a run something other than its program ended (row T86 case 5, ruling 142).
// timeout's 124 is the wrapper's, so it never says the runner failed: a FAIL
// line or a failing summary the runner printed makes the run red, and then the
// reason is failed_output; with none the run is not known. Before, redReason
// asked only failedByExit, true for every failed call, so a 124 over a printed
// FAIL line read red with the reason failed_exit, the exit read as the
// runner's.
//
// The controls keep failed_exit where the exit is the program's own: timeout
// passing a code of the runner's on (not 124), and a plain exit 1 over a
// printed FAIL line. Break: drop the stopped disjunct of redReason, or widen
// it to every failed call.
func TestT86Case5_AStoppedRunIsRedOnlyByTheRunnersOwnWords(t *testing.T) {
	for _, tc := range []struct {
		name  string
		c     call
		state State
		want  Reason
	}{
		{"timeout 124 over a failing summary", withOutput(timeoutRun(1, 124), outSummaryFail), Red, FailedOutput},
		{"timeout 124 over a printed FAIL line", withOutput(timeoutRun(1, 124), outFailLine), Red, FailedOutput},
		{"timeout 124 over output with no summary", withOutput(timeoutRun(1, 124), outNoSummary), Unknown, OutcomeUnknown},
		{"timeout 124 with its output not read", timeoutRun(1, 124), Unknown, OutcomeUnknown},
		{"control: timeout passing the runner's exit 2 on, over a failing summary", withOutput(timeoutRun(1, 2), outSummaryFail), Red, FailedExit},
		{"control: exit 1 over a printed FAIL line", withOutput(gateCall(1, "go-test", store.ExecFailed), outFailLine), Red, FailedExit},
		{"control: exit 1 over a failing summary", withOutput(gateCall(1, "go-test", store.ExecFailed), outSummaryFail), Red, FailedExit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantState(t, one(t, statesAt(t, 2, tc.c)), tc.state, tc.want)
		})
	}
}
