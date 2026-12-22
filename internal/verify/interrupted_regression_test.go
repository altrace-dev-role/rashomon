package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestT88_AnInterruptedRedByItsSummaryIsARegressionCandidate: a gate red by
// failed_output whose last run is a call that was interrupted, and whose
// output the hook kept as a failing summary, is regression-location's
// candidate, with or without an exit code on the call (the exit status of an
// interruption is the stop's). The controls keep every neighbour as it was: a
// fail line of an interrupted call decides nothing, as it decides nothing for
// a run whose exit status was its own (TestSTR43k); a call that failed by its
// exit over a failing summary, one that kept no output, and an interrupted
// call read in a wrapper are not this reading; a red whose outcome a pipe hid
// and the output gave still is one. Break: leave interruptedRed out of
// regressedHere, widen it to a fail line, drop the wrapper clause, or read any
// call that did not end ok.
func TestT88_AnInterruptedRedByItsSummaryIsARegressionCandidate(t *testing.T) {
	code := 130
	summary := &store.GateOutput{Kind: outSummaryFail, Parser: "go"}
	for _, c := range []struct {
		name string
		last RunRef
		want bool
	}{
		{"an interrupted call whose output kept its failing summary",
			RunRef{Seq: 3, Outcome: store.ExecInterrupted, GateOutput: summary}, true},
		{"an interrupted call with an exit code whose output kept its failing summary",
			RunRef{Seq: 3, Outcome: store.ExecInterrupted, ExitCode: &code, GateOutput: summary}, true},
		{"control: an interrupted call whose output kept a fail line",
			RunRef{Seq: 3, Outcome: store.ExecInterrupted, GateOutput: &store.GateOutput{Kind: outFailLine, Parser: "go"}}, false},
		{"control: a call that failed by its exit over a failing summary",
			RunRef{Seq: 3, Outcome: store.ExecFailed, GateOutput: summary}, false},
		{"control: an interrupted call that kept no output",
			RunRef{Seq: 3, Outcome: store.ExecInterrupted}, false},
		{"control: an interrupted call read in a wrapper",
			RunRef{Seq: 3, Outcome: store.ExecInterrupted, Wrapped: WrapRead, GateOutput: summary}, false},
		{"control: a call whose output a pipe hid the status of and gave the outcome",
			RunRef{Seq: 3, Outcome: store.ExecOK, OutcomeFrom: SourceOutput, GateOutput: summary}, true},
	} {
		last := c.last
		last.ToolUseID = "toolu_r"
		g := &GateState{State: Red, Reason: FailedOutput, LastGreen: &RunRef{Seq: 1}, LastRun: &last}
		if got := regressedHere(g, "toolu_r"); got != c.want {
			t.Errorf("%s: regressedHere %v, want %v", c.name, got, c.want)
		}
	}
}

// TestT88_TheNoteOfAnInterruptedRedSaysSoAndNamesNoExit: a green go test run,
// an edit, then a go test call that was interrupted and whose output kept its
// failing summary, with no exit code and with one, raises regression-location
// with the interrupted flag and the output provenance word, no exit code, and
// the note's interrupted rows: the full row names the file written between
// the runs, the degraded row counts the writes, and neither says a pipe hid
// the status or that the gate exited. Break: leave the flag or the word out of
// the fact, keep the call's exit code in it, or choose the pipe's row for it.
func TestT88_TheNoteOfAnInterruptedRedSaysSoAndNamesNoExit(t *testing.T) {
	for _, exit := range []int{0, 130} {
		red := withOutput(gateCall(8, "go", store.ExecInterrupted), outSummaryFail)
		red.exit = exit
		r := runOf(t, gateCall(2, "go", store.ExecOK), edit(3, "internal/a.go"), red)
		minuteClock(t, r)
		for i := range r.Declarations {
			r.Declarations[i].Project = strp("/repo")
		}
		pt := callPoint(t, r, 8)
		got := facts(t, r, 8, pt)
		if len(got) != 1 || got[0].Gate == nil {
			t.Fatalf("exit %d: regressionLocations = %+v, want one gate finding", exit, got)
		}
		g := got[0].Gate
		if g.State != Red || g.Reason != FailedOutput || !g.RedInterrupted || g.OutcomeFrom != OutcomeFromOutput ||
			g.ExitCode != nil || g.RedWrapped || g.Program != "go" {
			t.Errorf("exit %d: gate fact = %+v", exit, *g)
		}
		const lead = "rashomon record: the check 'go' passed earlier in this session (6 min ago) and its output reports a failure on this run, which was interrupted."
		view := viewAt(t, r, 8)
		if len(view.Findings) != 1 || view.Dropped != 0 {
			t.Fatalf("exit %d: SteerAt = %d findings, %d dropped; want 1, 0", exit, len(view.Findings), view.Dropped)
		}
		if want := lead + " Files written between the two runs: 'internal/a.go'."; view.Findings[0].Message.Text() != want {
			t.Errorf("exit %d: full row %q, want %q", exit, view.Findings[0].Message.Text(), want)
		}
		bare := *g
		bare.Paths, bare.PathsOmitted = nil, 0
		m := renderRegression(r, &declTimes{run: r}, Finding{Pattern: got[0].Pattern, Gate: &bare})
		if want := lead + " 1 file writes were recorded between the two runs."; m.Text() != want {
			t.Errorf("exit %d: degraded row %q, want %q", exit, m.Text(), want)
		}
	}
}
