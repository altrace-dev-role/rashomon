package verify

import (
	"cmp"
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// ssRow is one gate call of TestSS4_AStartTheRecordDoesNotShowReadsNotKnown,
// built through the stored record (runOf writes start_shown by the hook's
// write condition and noLeadingStep) and read through classify, so both bits
// are the ones newRun writes, never ones a row sets by hand.
type ssRow struct {
	name    string
	prog    string // the line's program, the runner's name stem and the output's parser
	kind    string // the runner kind; "" is shape.RunnerBuild
	line    string // the command line; "" is one command with no leading step
	loc     string // "" is "d:repo"
	outcome string // "" is store.ExecFailed
	exit    int    // 0: the call carries no exit code
	out     string // the gate_output kind; "" is none
	masked  string // "" is shape.MaskedNone
	rules   int    // the execution's rules version
	schema  int    // 0 is store.SchemaVersion
	unread  bool   // the declaration's location_unread, set by hand
	entered bool   // start_shown set by hand: the hook entered each step's directory, which the builder cannot stat
	bg      bool   // the call was moved to the background: its launch record is ok, with no exit code
	key     bool   // premise: the declaration carries start_shown
	hidden  bool   // want: startHidden
	exitBit bool   // want: runnersExit
	result  RunResult
	state   State
	reason  Reason
}

// record is c as one call at seq 1: declaration 1, execution 2.
func (c ssRow) record(t *testing.T) *store.Run {
	t.Helper()
	kind := cmp.Or(c.kind, shape.RunnerBuild)
	class := shape.VerbExecute
	if kind == shape.RunnerTest {
		class = shape.VerbTest
	}
	lit := call{seq: 1, tool: "Bash", prog: c.prog, class: class, runner: c.prog + "-" + kind, kind: kind,
		masked: cmp.Or(c.masked, shape.MaskedNone), outcome: cmp.Or(c.outcome, store.ExecFailed), exit: c.exit,
		loc: cmp.Or(c.loc, "d:repo"), line: c.line, schema: c.schema, rules: c.rules, bg: c.bg}
	if c.out != "" {
		lit.gateOutput = &store.GateOutput{Kind: c.out, Parser: c.prog}
	}
	run := runOf(t, lit)
	d := &run.Declarations[0]
	d.LocationUnread = c.unread
	if c.entered {
		d.StartShown = true
	}
	return run
}

// TestSS4_AStartTheRecordDoesNotShowReadsNotKnown pins the reader of
// start_shown (call schema 12; rulings 129, 130, 133, 134 item 3 and 140 item
// 3). On a class test line the key keeps a failed run's exit the runner's own,
// as part (ii) and part (iii) of exitIsRunners do, where the call has an exit
// code and its location was read; a bare line before call schema 12 has no key
// and its exit 1 reads not known (item (p)). On a line of any other kind that
// meets the write
// condition, the key's absence at 12 or later, with the location read and the
// line run as declared, sets startHidden: a cd before the runner may have
// failed and owned the exit (cd MISSING && go build ./...), so a failed exit
// reads not known unless the runner's own words say it failed. A passing run
// keeps its pass, and an interrupted one with a code reads not known, an
// under-claim in line with row T83.
//
// Break: drop the key branch, its location_unread test or its exit-code test;
// let part (iii) take exit 1; drop startHides' schema floor, its kind-test exclusion, its start_shown or
// location_unread test or its rewritten-line test; drop the startHidden case in
// resultOf, or any word of failedByWord; let stage() read the start bit.
func TestSS4_AStartTheRecordDoesNotShowReadsNotKnown(t *testing.T) {
	const cdTest, cdBuild = "cd sub && go test ./...", "cd sub && go build ./..."
	for _, c := range []ssRow{
		// Kind test: the key branch of exitIsRunners (ruling 129).
		{name: "test, bare line, exit 1, no summary: the key keeps the runner's red", prog: "go", kind: shape.RunnerTest,
			exit: 1, out: outNoSummary, key: true, exitBit: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "test behind a cd the hook entered, exit 1, no summary", prog: "go", kind: shape.RunnerTest, line: cdTest,
			exit: 1, out: outNoSummary, entered: true, key: true, exitBit: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "test behind a cd the hook did not see, exit 1, no summary", prog: "go", kind: shape.RunnerTest, line: cdTest,
			exit: 1, out: outNoSummary, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "test, bare line, exit 127, no summary: the shell's exit comes first", prog: "go", kind: shape.RunnerTest,
			exit: 127, out: outNoSummary, key: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "test, bare line, no exit code, no summary (row T83)", prog: "go", kind: shape.RunnerTest,
			out: outNoSummary, key: true, result: ResultStopped, state: Unknown, reason: OutcomeUnknown},
		{name: "test, the key beside location_unread (a record that contradicts itself), exit 1", prog: "go", kind: shape.RunnerTest,
			exit: 1, out: outNoSummary, unread: true, key: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "test behind a cd the hook did not see, pass line under exit 1: part (ii), and kind test never hides", prog: "go", kind: shape.RunnerTest, line: cdTest,
			exit: 1, out: outSummaryPass, exitBit: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "test, bare pytest, exit 2, no summary: the key keeps the runner's red", prog: "pytest", kind: shape.RunnerTest,
			exit: 2, out: outNoSummary, key: true, exitBit: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "test, bare line at call schema 11, exit 1, no summary: no key before 12, not known (item (p))", prog: "go", kind: shape.RunnerTest, schema: 11,
			exit: 1, out: outNoSummary, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},

		// Every other kind: startHides (rulings 129, 130 and 133).
		{name: "build behind a cd the hook did not see, exit 1 (cd MISSING && go build ./...)", prog: "go", line: cdBuild,
			exit: 1, hidden: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "build, bare line, exit 1", prog: "go",
			exit: 1, key: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "build behind a cd the hook entered, exit 1", prog: "go", line: cdBuild,
			exit: 1, entered: true, key: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "build behind a cd at call schema 11, exit 1: no key before 12", prog: "go", line: cdBuild, schema: 11,
			exit: 1, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "build behind an unread cd, exit 1: location_unread reads as before 12", prog: "go", line: "cd sub; go build ./...", loc: "u:repo",
			exit: 1, unread: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "lint behind a cd the hook did not see, exit 1", prog: "ruff", kind: shape.RunnerLint, line: "cd sub && ruff check .",
			exit: 1, hidden: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "type check behind a cd the hook did not see, exit 2 (cd MISSING && npx tsc --noEmit)", prog: "npx", kind: shape.RunnerTypecheck, line: "cd sub && npx tsc --noEmit",
			exit: 2, hidden: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "scan, bare line, exit 1", prog: "semgrep", kind: shape.RunnerScan, line: "semgrep scan",
			exit: 1, key: true, result: ResultFailed, state: Red, reason: FailedExit},

		// The runner's own words keep the red (failedByWord).
		{name: "build behind a cd the hook did not see, a failing summary at exit 2", prog: "make", line: "cd sub && make check",
			exit: 2, out: outSummaryFail, hidden: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "build behind a cd the hook did not see, a fail line at exit 1", prog: "go", line: cdBuild,
			exit: 1, out: outFailLine, hidden: true, result: ResultFailed, state: Red, reason: FailedExit},
		{name: "masked build behind a cd the hook did not see, a printed failing status", prog: "make", line: "cd sub && make release",
			masked: shape.MaskedBuild, outcome: store.ExecOK, out: outPrintedFail, rules: shape.PrintedStatusRulesVersion,
			hidden: true, result: ResultFailed, state: Red, reason: FailedExit},

		// What the bit leaves as it is, or reads toward not known.
		{name: "build behind a cd the hook did not see, a pass line under exit 2", prog: "go", line: cdBuild,
			exit: 2, out: outSummaryPass, hidden: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown},
		{name: "build behind a cd the hook did not see, interrupted at exit 130 (an under-claim, row T83)", prog: "go", line: cdBuild,
			outcome: store.ExecInterrupted, exit: 130, hidden: true, result: ResultStopped, state: Unknown, reason: OutcomeUnknown},
		{name: "build behind a cd the hook did not see, passed", prog: "go", line: cdBuild,
			outcome: store.ExecOK, hidden: true, result: ResultNone, state: Green, reason: OK},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := c.record(t)
			if got := r.Declarations[0].StartShown; got != c.key {
				t.Fatalf("premise: start_shown %v, want %v", got, c.key)
			}
			runs, _, _, _ := classify(r)
			if len(runs) != 1 {
				t.Fatalf("%d runs, want one", len(runs))
			}
			g := &runs[0]
			if got := g.MaskedByBits.startHidden(); got != c.hidden {
				t.Errorf("startHidden %v, want %v", got, c.hidden)
			}
			if got := g.MaskedByBits.runnersExit(); got != c.exitBit {
				t.Errorf("runnersExit %v, want %v", got, c.exitBit)
			}
			if got := g.MaskedByBits.stage(); got != 0 {
				t.Errorf("stage %d, want 0: a bit read as a stage", got)
			}
			if got := resultOf(g); got != c.result {
				t.Errorf("resultOf %d, want %d", got, c.result)
			}
			wantState(t, one(t, statesOf(t, r, 2)), c.state, c.reason)
		})
	}

	// A line another hook rewrote ran words the record does not hold: neither
	// bit, and its Location is "", so it joins no gate (classify, rewritten).
	for _, c := range []ssRow{
		{name: "rewritten test line with the key, exit 1, no summary", prog: "go", kind: shape.RunnerTest, exit: 1, out: outNoSummary, key: true},
		{name: "rewritten build line behind a cd the hook did not see, exit 1", prog: "go", line: cdBuild, exit: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := c.record(t)
			if got := r.Declarations[0].StartShown; got != c.key {
				t.Fatalf("premise: start_shown %v, want %v", got, c.key)
			}
			r.Executions[0].ExecutedDigest = "x" // the declaration's shape digest is ""
			runs, _, _, rewritten := classify(r)
			if len(runs) != 1 {
				t.Fatalf("%d runs, want one", len(runs))
			}
			g := &runs[0]
			if g.MaskedByBits.startHidden() || g.MaskedByBits.runnersExit() || g.Location != "" {
				t.Errorf("startHidden %v, runnersExit %v, location %q, want false, false, \"\"",
					g.MaskedByBits.startHidden(), g.MaskedByBits.runnersExit(), g.Location)
			}
			if !slices.Equal(rewritten, []int64{1}) {
				t.Errorf("rewritten %v, want [1]", rewritten)
			}
		})
	}
}

// TestSS4b_ADeclaredGateOnALineNoRunnerNamesKeepsItsRed pins ruling 130 (the
// twenty-second input): the absence of start_shown means something only where
// its write condition held. A trusted spec's build gate "release", argv
// [./build.sh] by prefix, and one failed ./build.sh at call schema 12 after an
// edit. No runner names the line, so the hook never asks whether the start was
// shown (shape.StartShownApplies is false), and the declared gate reads the
// failed exit red, as before 12. Break: let startHides read the key's absence
// without the write condition.
func TestSS4b_ADeclaredGateOnALineNoRunnerNamesKeepsItsRed(t *testing.T) {
	r := runOf(t, edit(1, "pkg/a.go"),
		call{seq: 2, tool: "Bash", prog: "./build.sh", class: shape.VerbExecute, outcome: store.ExecFailed, exit: 1, loc: "d:repo"})
	recorded(t, r, 2, "./build.sh")
	d := declOf(r, 2)
	if d.SchemaVersion < store.StartShownSchemaVersion || d.Shape.RunnerKind != nil || d.StartShown {
		t.Fatalf("premise: schema %d, runner kind %v, start_shown %v, want %d or later, none, false",
			d.SchemaVersion, d.Shape.RunnerKind, d.StartShown, store.StartShownSchemaVersion)
	}
	ranIn(r, "/repo", "")
	yes := true
	gate := spec.Declared{ID: "spec:release", Gate: spec.Gate{ID: "release", Kind: "build", Argv: []string{"./build.sh"}, Match: "prefix", Required: &yes}}
	snap, _ := dgLedger(r, dgSpec(spec.Trusted, gate), dgKey, dgPoint(10))
	got, ok := gateNamed(snap.Gates, "spec:release")
	if !ok {
		t.Fatalf("rows %+v hold no spec:release", snap.Gates)
	}
	if got.State != Red || got.Reason != FailedExit {
		t.Errorf("spec:release %s %s, want %s %s: the key's absence on a line no runner names says nothing",
			got.State, got.Reason, Red, FailedExit)
	}
}

// TestSS4c_TheStartBitTheExitBitAndTheStageReadApart: startHiddenBit,
// runnersExitBit and the masked_by id below them never read as each other. A
// layout row only: the writes are pinned through classify above.
func TestSS4c_TheStartBitTheExitBitAndTheStageReadApart(t *testing.T) {
	top := uint8(shape.MaskedByIDMax)
	for _, c := range []struct {
		m            maskedBits
		stage        uint8
		exit, hidden bool
	}{
		{maskedBits{startHiddenBit}, 0, false, true},
		{maskedBits{startHiddenBit | 2}, 2, false, true},
		{maskedBits{startHiddenBit | runnersExitBit}, 0, true, true},
		{maskedBits{startHiddenBit | runnersExitBit | top}, top, true, true},
		{maskedBits{runnersExitBit | top}, top, true, false},
		{maskedBits{top}, top, false, false},
	} {
		if c.m.stage() != c.stage || c.m.runnersExit() != c.exit || c.m.startHidden() != c.hidden {
			t.Errorf("%08b: stage %d exit %v hidden %v, want %d %v %v",
				c.m.b, c.m.stage(), c.m.runnersExit(), c.m.startHidden(), c.stage, c.exit, c.hidden)
		}
	}
}

// TestSS4d_ABackgroundEndIsReadAsTheRunsOwn pins exitIsRunners over the run
// as judged (ruling 104; TestBGO1a). A run moved to the background is filed
// at its launch with the launch's outcome, an empty output and no exit code;
// its end, an outcome_join, gives the outcome and the exit code (endedBy).
// The bit reads the end's, so a bare runner whose background end failed at
// exit 1 keeps its red, as in the foreground and as 1.0 read it, and each
// row reads as its foreground twin in TestSS4 and TestBR1. Break: read the
// launch record's outcome and exit code in exitIsRunners.
func TestSS4d_ABackgroundEndIsReadAsTheRunsOwn(t *testing.T) {
	const cdTest = "cd sub && go test ./..."
	for _, c := range []struct {
		ssRow
		end     string // the end's outcome
		endExit int    // the end's exit code
	}{
		{ssRow{name: "bare line, the end failed at exit 1, no summary", prog: "go", kind: shape.RunnerTest,
			key: true, exitBit: true, result: ResultFailed, state: Red, reason: FailedExit}, store.ExecFailed, 1},
		{ssRow{name: "behind a cd the hook did not see, the end failed at exit 1", prog: "go", kind: shape.RunnerTest, line: cdTest,
			result: ResultNoRun, state: Unknown, reason: OutcomeUnknown}, store.ExecFailed, 1},
		{ssRow{name: "behind a cd the hook did not see, the end failed at exit 4: part (iii)", prog: "go", kind: shape.RunnerTest, line: cdTest,
			exitBit: true, result: ResultFailed, state: Red, reason: FailedExit}, store.ExecFailed, 4},
		{ssRow{name: "bare line, the end failed at exit 127: the shell's exit comes first", prog: "go", kind: shape.RunnerTest,
			key: true, result: ResultNoRun, state: Unknown, reason: OutcomeUnknown}, store.ExecFailed, 127},
		{ssRow{name: "bare line, the end completed at exit 0", prog: "go", kind: shape.RunnerTest,
			key: true, result: ResultNone, state: Green, reason: OK}, store.ExecOK, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			c.bg, c.outcome, c.out = true, store.ExecOK, outNoSummary // the launch: PostToolUse, an empty stdout, no exit code
			r := c.record(t)
			if got := r.Declarations[0].StartShown; got != c.key {
				t.Fatalf("premise: start_shown %v, want %v", got, c.key)
			}
			x := &r.Executions[0]
			if !x.Backgrounded || x.ExitCode != nil || x.Outcome != store.ExecOK {
				t.Fatalf("premise: the launch record holds backgrounded %v, outcome %q, exit %v, want true, ok and none",
					x.Backgrounded, x.Outcome, x.ExitCode)
			}
			code := c.endExit
			r.OutcomeJoins = append(r.OutcomeJoins, store.OutcomeJoin{ToolUseID: x.ToolUseID, Outcome: c.end, ExitCode: &code})
			runs, _, _, _ := classify(r)
			if len(runs) != 1 {
				t.Fatalf("%d runs, want one", len(runs))
			}
			g := &runs[0]
			if got := g.MaskedByBits.runnersExit(); got != c.exitBit {
				t.Errorf("runnersExit %v, want %v", got, c.exitBit)
			}
			if got := g.MaskedByBits.startHidden(); got {
				t.Errorf("startHidden %v, want false: kind test never hides", got)
			}
			if got := resultOf(g); got != c.result {
				t.Errorf("resultOf %d, want %d", got, c.result)
			}
			wantState(t, one(t, statesOf(t, r, 2)), c.state, c.reason)
		})
	}
}
