package verify

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// brRow is one failed gate call of TestBR1_ARunnersOwnExitKeepsItsRed, built
// through the stored record and read through classify, so the bit is the one
// newRun writes, never one a row sets by hand.
type brRow struct {
	name    string
	prog    string // the line's program and runner, and the output's parser
	line    string // the command line; "" is one command with no leading step
	class   string // "" is shape.VerbTest
	outcome string // "" is store.ExecFailed
	exit    int    // 0: the failure carries no code (ExitCode nil)
	kind    string // the gate_output kind
	schema  int    // 0 is store.SchemaVersion
	unread  bool   // the declaration's location_unread
	bit     bool   // want: the run's exit is its runner's own (exitIsRunners)
	result  RunResult
	state   State
	reason  Reason
}

// record is r as one call at seq 1: declaration 1, execution 2.
func (r brRow) record(t *testing.T) *store.Run {
	t.Helper()
	outcome := r.outcome
	if outcome == "" {
		outcome = store.ExecFailed
	}
	c := gateCall(1, r.prog, outcome)
	c.prog, c.line, c.exit, c.schema = r.prog, r.line, r.exit, r.schema
	if r.class != "" {
		c.class = r.class
	}
	c.gateOutput = &store.GateOutput{Kind: r.kind, Parser: r.prog}
	run := runOf(t, c)
	run.Declarations[0].LocationUnread = r.unread
	return run
}

// TestBR1_ARunnersOwnExitKeepsItsRed pins the first commit of the
// bare-runner card (rulings 104 and 123 to 127): a failed call on a class
// test line that ran as declared keeps its red where its exit is the
// runner's own, by part (ii), the runner's passing summary, or part (iii),
// an exit a failed cd or pushd never gives (not 1 or 2) on a declaration at
// call schema 9 or later whose cd steps were read. Exits 126 and 127 come
// before both parts: the runner never started. Every other failed call reads
// as the 84 and 85 commit reads it. The two rows whose exit a failed cd also
// gives run behind cd sub, the line their names speak of; the bare line at
// call schema 12 keeps its red by start_shown, pinned in TestSS4_ (ruling 140
// item 3). Break: drop the 126 and 127 comparison,
// move it below part (ii), take exit 2 or 1 in, drop the schema floor or the
// location_unread test, or let a line of another class or a rewritten line
// carry the bit.
func TestBR1_ARunnersOwnExitKeepsItsRed(t *testing.T) {
	for _, c := range []brRow{
		// Part (iii).
		{name: "pytest exit 4, no summary", prog: "pytest", exit: 4, kind: outNoSummary,
			bit: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "pytest exit 3 at call schema 9, the floor", prog: "pytest", exit: 3, kind: outNoSummary, schema: 9,
			bit: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "pytest exit 4 at call schema 8, before location_unread", prog: "pytest", exit: 4, kind: outNoSummary, schema: 8,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "pytest exit 4, location unread (an unguarded cd DIR;)", prog: "pytest", exit: 4, kind: outNoSummary, unread: true,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "pytest exit 2, no summary (a failed cd in dash)", prog: "pytest", line: "cd sub && pytest", exit: 2, kind: outNoSummary,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "go exit 1, no summary (ruling 124)", prog: "go", line: "cd sub && go test ./...", exit: 1, kind: outNoSummary,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		// A failure with no code was ended by the harness or a person, not
		// the program: stopped, not known (row T83, ruling 146).
		{name: "failure with no code, no summary", prog: "go", kind: outNoSummary,
			result: ResultStopped, state: Unknown, reason: OutcomeUnknown},
		// Part (ii).
		{name: "pytest pass line under a failed exit 1", prog: "pytest", exit: 1, kind: outSummaryPass,
			bit: true, result: ResultFailed, state: Red, reason: FailedExit},
		// The pass word no longer keeps a red where the call ended with no
		// code: the stop reads first (row T83, ruling 146).
		{name: "pass line under a failure with no code", prog: "pytest", kind: outSummaryPass,
			bit: true, result: ResultStopped, state: Unknown, reason: OutcomeUnknown},
		// 126 and 127 before both parts (ruling 127).
		{name: "pytest exit 126, no summary", prog: "pytest", exit: 126, kind: outNoSummary,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "pytest exit 127, no summary", prog: "pytest", exit: 127, kind: outNoSummary,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "pytest exit 127 under a pass line", prog: "pytest", exit: 127, kind: outSummaryPass,
			result: ResultPassWord, state: Unknown, reason: OutcomeUnknown},
		// Controls: as the 84 and 85 commit reads them.
		{name: "control: class package, exit 4, no summary (go test ./... && go vet ./...)", prog: "go", class: shape.VerbPackage, exit: 4, kind: outNoSummary,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "control: interrupted at exit 4, no summary", prog: "pytest", outcome: store.ExecInterrupted, exit: 4, kind: outNoSummary,
			result: ResultStopped, state: Unknown, reason: OutcomeUnknown},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := c.record(t)
			runs, _, _, _ := classify(r)
			if len(runs) != 1 {
				t.Fatalf("%d runs, want one", len(runs))
			}
			g := &runs[0]
			if got := g.MaskedByBits.runnersExit(); got != c.bit {
				t.Errorf("runnersExit %v, want %v", got, c.bit)
			}
			if got := g.MaskedByBits.stage(); got != 0 {
				t.Errorf("stage %d, want 0: the bit read as a stage", got)
			}
			if got := resultOf(g); got != c.result {
				t.Errorf("resultOf %d, want %d", got, c.result)
			}
			wantState(t, one(t, statesOf(t, r, 2)), c.state, c.reason)
		})
	}

	// A line another hook rewrote ran words the record does not hold: no
	// bit, and its Location is "", so it joins no gate (classify, rewritten).
	// The ruling's row says Unknown; what the record gives is no gate at all.
	t.Run("rewritten line, exit 4, no summary", func(t *testing.T) {
		r := brRow{prog: "pytest", exit: 4, kind: outNoSummary}.record(t)
		r.Executions[0].ExecutedDigest = "x" // the declaration's shape digest is ""
		runs, _, _, rewritten := classify(r)
		if len(runs) != 1 {
			t.Fatalf("%d runs, want one", len(runs))
		}
		g := &runs[0]
		if g.MaskedByBits.runnersExit() || resultOf(g) != ResultNoRun || g.Location != "" {
			t.Errorf("runnersExit %v, resultOf %d, location %q, want false, %d, \"\"",
				g.MaskedByBits.runnersExit(), resultOf(g), g.Location, ResultNoRun)
		}
		if !slices.Equal(rewritten, []int64{1}) {
			t.Errorf("rewritten %v, want [1]", rewritten)
		}
		for _, s := range statesOf(t, r, 2) {
			if s.LastRun != nil && s.LastRun.Seq == 1 {
				t.Errorf("gate %s took the rewritten run: %s %s", s.Gate, s.State, s.Reason)
			}
		}
	})
}

// TestBR1_TheBitAndTheStageReadApart: the high bit of MaskedByBits and the
// masked_by id below it never read as each other. A layout row only: the
// write is pinned through classify above.
func TestBR1_TheBitAndTheStageReadApart(t *testing.T) {
	for _, c := range []struct {
		m     maskedBits
		stage uint8
		bit   bool
	}{
		{maskedBits{0}, 0, false},
		{maskedBits{2}, 2, false},
		{maskedBits{runnersExitBit}, 0, true},
		{maskedBits{runnersExitBit | 2}, 2, true},
		{maskedBits{uint8(shape.MaskedByIDMax)}, uint8(shape.MaskedByIDMax), false},
	} {
		if c.m.stage() != c.stage || c.m.runnersExit() != c.bit {
			t.Errorf("%08b: stage %d bit %v, want %d %v", c.m.b, c.m.stage(), c.m.runnersExit(), c.stage, c.bit)
		}
	}
}
