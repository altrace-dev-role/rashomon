package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestBGO_AFailedJoinWinsOverAPassedJoin (STORE-1): a background run with two
// outcome_joins for its call, a pass read first and its failure after, is
// judged by the failure: a join that lands ahead of the call's real end,
// whoever wrote it, turns no failed run green. The same two in the other
// order read red too, and two of one outcome keep the first. Premise: the
// passed join alone reads green. Break: keep the first join for an id
// whatever it says, which read the pair green.
func TestBGO_AFailedJoinWinsOverAPassedJoin(t *testing.T) {
	join := func(outcome string, exit int) store.OutcomeJoin {
		return store.OutcomeJoin{Outcome: outcome, ExitCode: &exit}
	}
	for _, c := range []struct {
		name   string
		joins  []store.OutcomeJoin
		state  State
		reason Reason
	}{
		{"premise: a pass alone", []store.OutcomeJoin{join(store.ExecOK, 0)}, Green, OK},
		{"a pass, then the failure", []store.OutcomeJoin{join(store.ExecOK, 0), join(store.ExecFailed, 1)}, Red, FailedExit},
		{"the failure, then a pass", []store.OutcomeJoin{join(store.ExecFailed, 1), join(store.ExecOK, 0)}, Red, FailedExit},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := ssRow{prog: "go", kind: shape.RunnerTest, bg: true, outcome: store.ExecOK, out: outNoSummary}.record(t)
			x := &r.Executions[0]
			if !x.Backgrounded || !r.Declarations[0].StartShown {
				t.Fatalf("premise: backgrounded %v, start_shown %v, want both", x.Backgrounded, r.Declarations[0].StartShown)
			}
			for _, j := range c.joins {
				j.ToolUseID = x.ToolUseID
				r.OutcomeJoins = append(r.OutcomeJoins, j)
			}
			wantState(t, one(t, statesOf(t, r, 2)), c.state, c.reason)
		})
	}
	two := &store.Run{OutcomeJoins: []store.OutcomeJoin{join(store.ExecFailed, 1), join(store.ExecFailed, 2)}}
	if got := taskEnds(two)[""]; got == nil || *got.ExitCode != 1 {
		t.Errorf("two failed joins of one call: kept %+v, want the first, exit 1", got)
	}
}
