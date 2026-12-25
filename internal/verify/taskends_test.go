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

// TestW8_AJoinWithAnExitCodeWinsOverOneWithNone: of two outcome_joins for one
// call that are not a pass, the one that carries an exit code is the run's
// end, whichever was read first: a failure with no code reads as a run
// something else stopped (stopsRun), and the first read kept it over the
// join that said the run failed with 1. A pass never wins by its code, and
// two joins with a code, or two with none, keep the first. Break: keep the
// first of two joins that are not a pass.
func TestW8_AJoinWithAnExitCodeWinsOverOneWithNone(t *testing.T) {
	coded := func(outcome string, exit int) store.OutcomeJoin {
		return store.OutcomeJoin{Outcome: outcome, ExitCode: &exit}
	}
	bare := func(outcome string) store.OutcomeJoin { return store.OutcomeJoin{Outcome: outcome} }
	for _, c := range []struct {
		name  string
		joins []store.OutcomeJoin
		want  int // the index of the join kept
	}{
		{"no code, then a code", []store.OutcomeJoin{bare(store.ExecFailed), coded(store.ExecFailed, 1)}, 1},
		{"a code, then no code", []store.OutcomeJoin{coded(store.ExecFailed, 1), bare(store.ExecFailed)}, 0},
		{"an interrupt, then a code", []store.OutcomeJoin{bare(store.ExecInterrupted), coded(store.ExecFailed, 2)}, 1},
		{"a code, then an interrupt", []store.OutcomeJoin{coded(store.ExecFailed, 2), bare(store.ExecInterrupted)}, 0},
		{"two codes", []store.OutcomeJoin{coded(store.ExecFailed, 1), coded(store.ExecFailed, 2)}, 0},
		{"two with none", []store.OutcomeJoin{bare(store.ExecFailed), bare(store.ExecInterrupted)}, 0},
		{"no code, then a pass with one", []store.OutcomeJoin{bare(store.ExecFailed), coded(store.ExecOK, 0)}, 0},
		{"a pass, no code, then a code", []store.OutcomeJoin{coded(store.ExecOK, 0), bare(store.ExecFailed), coded(store.ExecFailed, 1)}, 2},
	} {
		run := &store.Run{OutcomeJoins: c.joins}
		if got := taskEnds(run)[""]; got != &run.OutcomeJoins[c.want] {
			t.Errorf("%s: kept %+v, want join %d", c.name, got, c.want)
		}
	}
	// The run's state follows the join kept: failed by its exit, not stopped.
	for _, joins := range [][]store.OutcomeJoin{
		{bare(store.ExecFailed), coded(store.ExecFailed, 1)},
		{coded(store.ExecFailed, 1), bare(store.ExecFailed)},
	} {
		r := ssRow{prog: "go", kind: shape.RunnerTest, bg: true, outcome: store.ExecOK, out: outNoSummary}.record(t)
		for _, j := range joins {
			j.ToolUseID = r.Executions[0].ToolUseID
			r.OutcomeJoins = append(r.OutcomeJoins, j)
		}
		wantState(t, one(t, statesOf(t, r, 2)), Red, FailedExit)
	}
}
