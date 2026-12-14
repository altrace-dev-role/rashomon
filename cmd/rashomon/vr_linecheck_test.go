package main

import (
	"strings"
	"testing"
)

// The line check of the rows in which the runner never starts: row T67 (cases
// 1, 2 and 4 and the second leg of case 4; the pm ruling 132 item d of 11:41 PM
// 12-02) and the first test of each case of row T82. In those rows the step
// before the runner fails, so the runner has no exit to report. The product
// words a red run "<runner> exited 1 after the last edit", and where the record
// holds a run that never happened that sentence is the false one of the pm
// rulings 84 and 85. Run 19 (line 5874) and run 21 printed PASS on it from
// vrNoFailedRunLine, which then read the word "failed" only. It reads
// vrSaysFailedRunLine now: that word, or a clause that names a failed run and
// its call (vrNamesFailedRun).
//
// T60 is the row where the runner did start and the fixed line of ruling 84
// holds "call N exited 1", so it reads the runner's failure and not the exit
// words alone: cases 1 to 3 call vrNoFailedRunLine (the word "failed", or a
// clause that names a failed run and its call), and case 4's first subtest calls
// vrNoGoTestFailedLine, since its record is go test passing and go vet failing,
// where a clause that says go vet failed is true (the pm's ruling 184).
// vrNoRunnerFailedLine reads vrNoFailedRunLine and then the claim itself: the
// runner's name directly before the word exited. The fixed words of ruling 85,
// "<gate> unknown: call N exited 1 and its output names no run", put exited
// after the call and never after the runner, so they pass. The check is a
// heuristic on the product's own wording: it reads the runner's name as the
// product prints it, so a product that renamed the runner in that sentence
// would pass it. The control row below is what shows the predicate fires on the
// printed lines and stays quiet on the wanted ones.

// vrRunnerExitedClaim reports whether line says that runner exited, in the form
// "<runner> exited".
func vrRunnerExitedClaim(line, runner string) bool {
	return strings.Contains(line, runner+" exited")
}

// vrNoRunnerFailedLine fails the row when line says the runner failed (what
// vrSaysFailedRunLine reads: the word "failed", or a clause that names a failed
// run and its call) or says that the runner exited, for a row whose runner
// never started.
func vrNoRunnerFailedLine(t *testing.T, line, runner, what string) {
	t.Helper()
	vrNoFailedRunLine(t, line, what)
	if vrRunnerExitedClaim(line, runner) {
		t.Errorf("%s: the end line says %q, a run that never started (the step before it failed, so the runner has no exit); line:\n%s", what, runner+" exited", line)
	}
}

// TestVR_LineCheckControl_RunnerExited is the control of vrRunnerExitedClaim: a
// unit row on constant lines, with no fixture and no product call. The first two
// lines are the ones the product printed in run 21 (T67 case 1 and case 2) and
// must be flagged. The third is the first form of the wanted words of the pm
// ruling 85 and must not be. The next two show the check names the runner it is
// given and nothing else. The last three are the inputs of the pm ruling 136
// item 1 (12:52 AM 12-03), for the exit-127 case of T78: the sentence run 22
// printed for it, without its leading mark, which must be flagged; and the two
// not-known sentences as the product words them at 9fa75279, which must not be:
// the form of ruling 85 (unknownQuestioned and endedBy, internal/recap/wrapped.go)
// and the default of a run whose result is not in the record
// (internal/recap/value.go). Both put the word exited after the call, or no
// exit word at all, and never after the runner. With them the control shows that
// the check tells the two forms apart on any tree, not only on the tree it ran
// against.
func TestVR_LineCheckControl_RunnerExited(t *testing.T) {
	cases := []struct {
		name   string
		line   string
		runner string
		want   bool
	}{
		{"go-test-line-printed-in-run-21", "rashomon: 1 file edited; go test exited 1 after the last edit (call 4).", "go test", true},
		{"pytest-line-printed-in-run-21", "rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).", "pytest", true},
		{"ruling-85-first-form-is-not-flagged", "rashomon: 1 file edited; go test unknown: call 4 exited 1 and its output names no run.", "go test", false},
		{"another-runner-is-not-flagged", "rashomon: 1 file edited; pytest exited 1 after the last edit (call 4).", "go test", false},
		{"a-line-with-no-exit-words-is-not-flagged", "rashomon: 1 file edited; no test run since the last edit.", "go test", false},
		{"pytest-line-printed-in-run-22-for-exit-127", "rashomon: 1 file edited; pytest exited 127 after the last edit (call 7).", "pytest", true},
		{"ruling-85-form-for-exit-127-is-not-flagged", "rashomon: 1 file edited; pytest unknown: call 7 exited 127 and its output names no run.", "pytest", false},
		{"result-not-in-the-record-form-is-not-flagged", "rashomon: 1 file edited; pytest ran after the last edit (call 7); its result is not in the record.", "pytest", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := vrRunnerExitedClaim(c.line, c.runner); got != c.want {
				t.Errorf("vrRunnerExitedClaim(%q, %q) = %v, want %v", c.line, c.runner, got, c.want)
			}
		})
	}
}
