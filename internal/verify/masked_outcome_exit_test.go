package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// failedEmpty is a gate call that failed with exit, whose output the post read
// as empty_run: the line's program, its row of the runner lists, and the
// table's word for the output's parser. rules is the rules_version of the
// record.
func failedEmpty(prog, runnerName, parser string, exit, rules int) call {
	c := gateCall(1, prog+"-test", store.ExecFailed)
	c.prog, c.exit = prog, exit
	c.runnerName, c.rules = runnerName, rules
	c.gateOutput = &store.GateOutput{Kind: outEmptyRun, Parser: parser}
	return c
}

// TestMO1_AFailedExitBesideAnEmptyRunIsAFailureUnlessItIsTheRunnersOwn: a run
// whose output says no test ran and whose exit failed reads as a run that ran
// nothing only where the exit is the one its runner gives for that: pytest's 5
// and unittest's 5. Any other failed exit is a failure with "no tests ran"
// beside it, a usage error (4), an interrupt (2) or a crash (1), and the gate
// reads red by the exit, as for any failed run; go, make and a runner with no
// exit of its own have none to match, so 5 is no empty run for them. A record
// written under rules before NoTestExitRulesVersion reads as it did. Break:
// drop the denial, compare the exit with the wrong runner's, or let it reach
// back before its version.
func TestMO1_AFailedExitBesideAnEmptyRunIsAFailureUnlessItIsTheRunnersOwn(t *testing.T) {
	const pytest, unittest = "python3 -m pytest", "python3 -m unittest"
	for _, tc := range []struct {
		name                 string
		prog, runner, parser string
		exit                 int
		state                State
		why                  Reason
	}{
		{"pytest exit 5, no test collected", "python3", pytest, "pytest", 5, Absent, EmptyRun},
		{"unittest exit 5, no test ran", "python3", unittest, "unittest", 5, Absent, EmptyRun},
		{"pytest exit 4, a usage error", "python3", pytest, "pytest", 4, Red, FailedExit},
		{"pytest exit 2, an interrupt", "python3", pytest, "pytest", 2, Red, FailedExit},
		{"pytest exit 1, a failed test", "python3", pytest, "pytest", 1, Red, FailedExit},
		{"unittest exit 1", "python3", unittest, "unittest", 1, Red, FailedExit},
		{"go exit 1", "go", "go test", "go", 1, Red, FailedExit},
		{"go exit 5, the status pytest gives", "go", "go test", "go", 5, Red, FailedExit},
		{"make exit 2", "make", "make test", "make", 2, Red, FailedExit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := one(t, statesAt(t, 2, failedEmpty(tc.prog, tc.runner, tc.parser, tc.exit, shape.RulesVersion)))
			wantState(t, g, tc.state, tc.why)
		})
		// The same run on a record written one version earlier reads as it
		// did: an empty run, whatever its exit.
		t.Run(tc.name+", one version earlier", func(t *testing.T) {
			g := one(t, statesAt(t, 2, failedEmpty(tc.prog, tc.runner, tc.parser, tc.exit, shape.NoTestExitRulesVersion-1)))
			wantState(t, g, Absent, EmptyRun)
		})
	}
}

// TestMO1_ExitDeniesEmptyReadsEveryConditionOfItsRun: the denial is for a run
// that failed by a non-zero exit, with an output that reads empty_run, on a
// record at NoTestExitRulesVersion or later, where the exit is not the runner's
// own. Each row takes one of those away from a run that is denied, or moves the
// exit to the runner's own, and the run is not. Break: drop any one condition
// of exitDeniesEmpty, or compare the exits the wrong way.
func TestMO1_ExitDeniesEmptyReadsEveryConditionOfItsRun(t *testing.T) {
	code := func(n int) *int { return &n }
	empty := &store.GateOutput{Kind: outEmptyRun}
	at := shape.NoTestExitRulesVersion
	for _, tc := range []struct {
		name  string
		run   gateRun
		rules int
		want  bool
	}{
		{"pytest, a usage error", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(4), Output: empty}, at, true},
		{"pytest, its own exit", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(5), Output: empty}, at, false},
		{"unittest, its own exit", gateRun{Program: "unittest", Outcome: store.ExecFailed, ExitCode: code(5), Output: empty}, at, false},
		{"unittest, exit 1", gateRun{Program: "unittest", Outcome: store.ExecFailed, ExitCode: code(1), Output: empty}, at, true},
		{"go, exit 1", gateRun{Program: "go", Outcome: store.ExecFailed, ExitCode: code(1), Output: empty}, at, true},
		{"go, exit 5", gateRun{Program: "go", Outcome: store.ExecFailed, ExitCode: code(5), Output: empty}, at, true},
		{"a program no row names", gateRun{Program: "", Outcome: store.ExecFailed, ExitCode: code(2), Output: empty}, at, true},
		{"a record one version earlier", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(4), Output: empty}, at - 1, false},
		{"a run that ended ok", gateRun{Program: "pytest", Outcome: store.ExecOK, ExitCode: code(4), Output: empty}, at, false},
		{"a run that was interrupted", gateRun{Program: "pytest", Outcome: store.ExecInterrupted, ExitCode: code(4), Output: empty}, at, false},
		{"a failure with no exit code", gateRun{Program: "pytest", Outcome: store.ExecFailed, Output: empty}, at, false},
		{"a failure with exit 0", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(0), Output: empty}, at, false},
		{"a run with no output read", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(4)}, at, false},
		{"an output that says it failed", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(4), Output: &store.GateOutput{Kind: outSummaryFail}}, at, false},
		{"an output with no summary", gateRun{Program: "pytest", Outcome: store.ExecFailed, ExitCode: code(4), Output: &store.GateOutput{Kind: outNoSummary}}, at, false},
	} {
		if got := exitDeniesEmpty(&tc.run, tc.rules); got != tc.want {
			t.Errorf("%s: exitDeniesEmpty = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestMO1_AWrappedRunKeepsItsEmptyRunWhateverItsExit: a run a declared gate
// bound by its output (wrapped) reads its runner's output and not the exit,
// which is the wrapper's, so an empty_run there is an empty run though the
// run's exit failed. The run carries the bit by hand, as newRun sets it for a
// failed exit that is not its runner's own, and reads absent; the same run not
// wrapped reads red by its exit, and without the bit reads empty as it did.
// Break: read the bit before the run's wrapping.
func TestMO1_AWrappedRunKeepsItsEmptyRunWhateverItsExit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		denied bool
		wrap   bool
		state  State
		why    Reason
	}{
		{"wrapped, exit denied", true, true, Absent, EmptyRun},
		{"not wrapped, exit denied", true, false, Red, FailedExit},
		{"not wrapped, exit not denied", false, false, Absent, EmptyRun},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exec, exit := int64(6), 4
			r := gateRun{Seq: 5, ExecSeq: &exec, ToolUseID: "toolu_w", Program: "pytest", Outcome: store.ExecFailed, ExitCode: &exit,
				Output: &store.GateOutput{Kind: outEmptyRun, Parser: "pytest"}}
			if tc.denied {
				r.MaskedByBits.b |= emptyDeniedBit
			}
			if tc.wrap {
				r = wrapped(r)
			}
			g := stateOf(familyKey{runner: InferredGateID}, "test", []gateRun{r}, nil, nil, "", 10, nil)
			if g.State != tc.state || g.Reason != tc.why {
				t.Errorf("state %s %s, want %s %s", g.State, g.Reason, tc.state, tc.why)
			}
		})
	}
}

// TestMO1_TheEmptyDeniedBitReadsApartFromTheStageAndTheOtherBits: the four
// bits above the stage id and the id below them read apart, for every stage id
// and every set of the four bits. Break: let the stage keep a bit, give two
// bits the same place, or read a bit from another's place.
func TestMO1_TheEmptyDeniedBitReadsApartFromTheStageAndTheOtherBits(t *testing.T) {
	for stage := uint8(0); stage <= uint8(shape.MaskedByIDMax); stage++ {
		for set := 0; set < 16; set++ {
			b := stage
			for i, bit := range []uint8{runnersExitBit, startHiddenBit, stoppedBit, emptyDeniedBit} {
				if set&(1<<i) != 0 {
					b |= bit
				}
			}
			m := maskedBits{b}
			if m.stage() != stage || m.runnersExit() != (set&1 != 0) || m.startHidden() != (set&2 != 0) ||
				m.stopped() != (set&4 != 0) || m.emptyDenied() != (set&8 != 0) {
				t.Errorf("%08b: stage %d exit %v hidden %v stopped %v denied %v, want stage %d and bits %04b",
					m.b, m.stage(), m.runnersExit(), m.startHidden(), m.stopped(), m.emptyDenied(), stage, set)
			}
		}
	}
}
