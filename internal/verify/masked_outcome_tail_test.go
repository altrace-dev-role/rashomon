package verify

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// tailedUnits is `go test ./... 2>&1 | tail -5` or the line of another
// per-unit runner: an ok run whose status the pipe hid, recorded at the
// build's rules with the runner's words, and the post's reading of its output
// as kind. by is the stage that hid the status; "" with masked none is the
// bare line. tailedPytest is its twin for a runner that prints one summary.
func tailedUnits(seq int64, prog, runnerName, by, kind string) call {
	c := gateCall(seq, prog+"-test", store.ExecOK)
	c.prog = prog
	c.runnerName, c.rules = runnerName, shape.RulesVersion
	if by != "" {
		// A hidden status never reaches the test class (runOf): the piped line
		// is an execute-class line that names a runner.
		c.class, c.masked, c.maskedBy = shape.VerbExecute, shape.MaskedTest, by
	}
	if kind != "" {
		c.gateOutput = &store.GateOutput{Kind: kind, Parser: prog}
	}
	return c
}

// TestMO1_ATailOfAPerUnitRunnerKeepsItsEmptyRunMasked: a per-unit runner
// prints a result for each package, target or module, so a tail holds the last
// units' lines, and "no test files" in it is one unit's. The run stays masked,
// with no provenance, where a tail of a runner that prints one summary (pytest)
// reads the run ran nothing. Maven and Gradle are read by their tables' words
// whichever way the line launched them: the mvnw and gradlew scripts' runs are
// recorded with the parser the row names, mvn and gradle, and verify takes the
// program from the runner's row, not from the line's first word. Break: let
// tailedPerUnit answer false, drop the mark from the Maven or Gradle row, or
// drop its alias, and the window reads Absent again.
func TestMO1_ATailOfAPerUnitRunnerKeepsItsEmptyRunMasked(t *testing.T) {
	for _, tc := range []struct{ prog, name, parser string }{
		{"go", "go test", "go"}, {"cargo", "cargo test", "cargo"},
		{"mvn", "mvn test", "mvn"}, {"mvnw", "mvnw test", "mvn"},
		{"gradle", "gradle test", "gradle"}, {"gradlew", "gradlew test", "gradle"},
	} {
		c := tailedUnits(1, tc.prog, tc.name, "tail", "empty_run")
		c.gateOutput.Parser = tc.parser
		g := one(t, statesAt(t, 2, c))
		wantState(t, g, MaskedInconclusive, MaskedNoSuccessLine)
		if g.LastRun == nil || g.LastRun.OutcomeFrom != SourceExit {
			t.Errorf("%s tail: run ref %+v, want no outcome_from", tc.prog, g.LastRun)
		}
	}
}

// TestMO1_ThePerUnitTailRuleIsNarrow: the rule takes away two readings
// through a tail of a per-unit runner on a record at 25 or later, an empty_run
// and, where the runner prints no word on the whole run (go test, cargo test),
// a pass, and nothing beside them. Every other row is a control that reads as
// it did: another stage (the whole output is kept), another runner (one
// summary, so its tail holds the run's), a pass Maven's or Gradle's end line
// proves (gateout.WholeRun), a fail read through the same tail, a line that
// hid nothing, and a record written under rules that do not know the rule.
// Break: drop the stage, the runner or the version from tailedPerUnit, and its
// row turns masked.
func TestMO1_ThePerUnitTailRuleIsNarrow(t *testing.T) {
	for _, tc := range []struct {
		name  string
		c     call
		state State
		why   Reason
		from  OutcomeSource
	}{
		{"go through tee", tailedUnits(1, "go", "go test", "tee", "empty_run"), Absent, EmptyRun, SourceOutput},
		{"go through cat", tailedUnits(1, "go", "go test", "cat", "empty_run"), Absent, EmptyRun, SourceOutput},
		{"go tail, summary_pass", tailedUnits(1, "go", "go test", "tail", "summary_pass"), MaskedInconclusive, MaskedWithSuccessLine, SourceExit},
		{"cargo tail, summary_pass", tailedUnits(1, "cargo", "cargo test", "tail", "summary_pass"), MaskedInconclusive, MaskedWithSuccessLine, SourceExit},
		{"go through tee, summary_pass", tailedUnits(1, "go", "go test", "tee", "summary_pass"), Green, OK, SourceOutput},
		{"go tail, summary_fail", tailedUnits(1, "go", "go test", "tail", "summary_fail"), Red, FailedOutput, SourceOutput},
		{"go tail, no_summary", tailedUnits(1, "go", "go test", "tail", "no_summary"), MaskedInconclusive, MaskedNoSuccessLine, SourceExit},
		{"go with nothing hidden", tailedUnits(1, "go", "go test", "", "empty_run"), Absent, EmptyRun, SourceExit},
		{"mvn through tee", tailedUnits(1, "mvn", "mvn test", "tee", "empty_run"), Absent, EmptyRun, SourceOutput},
		{"mvn tail, summary_pass", tailedUnits(1, "mvn", "mvn test", "tail", "summary_pass"), Green, OK, SourceOutput},
		{"mvn tail, summary_fail", tailedUnits(1, "mvn", "mvn test", "tail", "summary_fail"), Red, FailedOutput, SourceOutput},
		{"gradle through tee", tailedUnits(1, "gradle", "gradle test", "tee", "empty_run"), Absent, EmptyRun, SourceOutput},
		{"gradle tail, summary_pass", tailedUnits(1, "gradle", "gradle test", "tail", "summary_pass"), Green, OK, SourceOutput},
		{"gradle tail, summary_fail", tailedUnits(1, "gradle", "gradle test", "tail", "summary_fail"), Red, FailedOutput, SourceOutput},
		{"pytest tail", tailedPytest(1, "tail", "empty_run"), Absent, EmptyRun, SourceOutput},
	} {
		g := one(t, statesAt(t, 2, tc.c))
		wantState(t, g, tc.state, tc.why)
		if g.LastRun == nil || g.LastRun.OutcomeFrom != tc.from {
			t.Errorf("%s: run ref %+v, want outcome_from %v", tc.name, g.LastRun, tc.from)
		}
	}

	// A record written under 24 or earlier reads as it was: the rule starts at
	// PerUnitTailRulesVersion and does not reach back.
	old := tailedUnits(1, "go", "go test", "tail", "empty_run")
	old.rules = shape.PerUnitTailRulesVersion - 1
	g := one(t, statesAt(t, 2, old))
	wantState(t, g, Absent, EmptyRun)
	if g.LastRun == nil || g.LastRun.OutcomeFrom != SourceOutput {
		t.Errorf("a record at %d: run ref %+v, want outcome_from output", old.rules, g.LastRun)
	}
}
