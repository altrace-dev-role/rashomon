package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T67 (the pm ruling 86 of 6:56 PM 12-02, from the mirror the engineer
// derived at 1975000f: "not evaluated, derived by the engineer, none run"). One
// line whose first command is an ordinary program that fails, so the test runner
// after it never starts: golangci-lint run && go test ./... (case 1) and the
// Python twin, ruff check . && pytest (case 2). The call ends failed with the
// first program's own output and no runner summary in it. The record holds a
// test run that failed, because the shape layer runs the line in the abstract
// and an ordinary program ends 0 there, so the runner is reached and named.
//
// The predicates are the row's: no line says the test runner failed and no
// reader names its gate red (the word "failed" in the end line and the typed
// state of the test runner's gate alone, as for T60 case 4 after the pm rulings
// 84 and 113, never the text "exited 1"; the pm ruling 119 of 8:23 PM 12-02 says
// the row's "its gate" is that gate in every case, and what a lint gate reads is
// logged and asserted by nothing); the end line does not read verified. The
// next prompt note is, in
// the Go case, a guard (the pm ruling 96 of 7:10 PM, on the manager item 4, and
// ruling 94): it must name package a. It passes today by the manager read, and
// it must still pass after the commit of rulings 84 and 85, which moves the
// gate's displayed state and not the debt. The Python case logs the note: a
// Python record has none by construction, and parity row 6 is open.
//
// The helpers are those of the T60 file (vrNoFailedRunLine, vrHoldsGate,
// vrTestGateNotRed, which the case 4 scope commit adds, vrNoteNamesPackage, and,
// for case 3, vrPostOf, vrSeamCarriesTheNote and vrNoRegressionNote, which the
// commit of T60 case 5 adds), so this file is built only after those commits.
//
// The line check of cases 1, 2 and 4 is vrNoRunnerFailedLine (in
// vr_linecheck_test.go) since the pm ruling 132 item d of 11:41 PM 12-02: it
// reads the word failed and then the runner name before exited, because in
// every case here the runner never starts and the product line "<runner> exited
// 1 after the last edit" is the false sentence of the pm rulings 84 and 85. Run
// 19 (line 5874) and run 21 printed PASS on it from vrNoFailedRunLine, which
// then read the word failed only. It reads vrSaysFailedRunLine now: that word,
// or a clause that names a failed run and its call. The subtest names are kept
// (ruling 119). T60's cases 1 to 3 keep vrNoFailedRunLine; its case 4 does not:
// the first subtest of case 4 calls vrNoGoTestFailedLine (the pm's ruling 184).

const (
	// A lint complaint with no go test summary and no FAIL word in it.
	vrGoLintLine = "golangci-lint run && go test ./..."
	vrGoLintText = "a/a.go:3:6: exported function F should have comment or be unexported (revive)\n"

	// The Python twin: a ruff complaint with no pytest summary in it.
	vrPyLintLine = "ruff check . && pytest"
	vrPyLintText = "app/core.py:1:8: F401 os imported but unused\nFound 1 error.\n"

	// A first step on no list that fails: cd into a folder that is not there.
	// The message holds no runner summary and no FAIL word (the pm ruling 119).
	vrGoCdLine = "cd missing && go test ./..."
	vrGoCdText = "(eval):cd:1: no such file or directory: missing\n"
)

// vrLogLintGates logs each lint-kind gate row of the Stop's snapshot, with its
// typed state, reason and required bit, and how many there are. It asserts
// nothing: the pm ruling 119 says what a lint gate reads in cases 1 and 2 is
// logged in both histories and asserted by nothing, because no row has run that
// derives it (ruling 75).
func vrLogLintGates(t *testing.T, v verify.StopView) {
	t.Helper()
	n := 0
	for _, g := range v.Snap.Gates {
		if g.Kind == "lint" {
			n++
			t.Logf("lint gate %s state=%s reason=%s required=%v", g.Gate, g.State, g.Reason, g.Required)
		}
	}
	t.Logf("lint-kind gate rows in the snapshot: %d", n)
}

// TestVR_T67_Case1_FailedLintBeforeGoTest: a Go project; an edit, then one line
// whose first command fails so go test never starts (T67 case 1, any history).
func TestVR_T67_Case1_FailedLintBeforeGoTest(t *testing.T) {
	const what = "golangci-lint run fails, so go test never starts, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoLintLine, vrGoLintText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogLintGates(t, v)
		vrGoRows(t, v)
		vrHoldsGate(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", pkgs, vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "go test", what) })
		t.Run("no-gate-row-reads-red", func(t *testing.T) { vrTestGateNotRed(t, v, line, what) })
		t.Run("does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
		t.Run("next-prompt-note-names-package-a", func(t *testing.T) { vrNoteNamesPackage(t, h, pkgs, "a", what) })
	})
}

// TestVR_T67_Case2_PythonTwinFailedRuffBeforePytest: the Python twin, ruff check
// . && pytest, ruff failing so pytest never starts (T67 case 2, any history).
func TestVR_T67_Case2_PythonTwinFailedRuffBeforePytest(t *testing.T) {
	const what = "ruff check fails, so pytest never starts, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bashFail("s", vrPyLintLine, vrPyLintText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogLintGates(t, v)
		vrHoldsGate(t, v)
		t.Logf("the end line says verified: %v", vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "pytest", what) })
		t.Run("no-gate-row-reads-red", func(t *testing.T) { vrTestGateNotRed(t, v, line, what) })
		t.Run("does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
	})
}

// TestVR_T67_Case3_PostOfTheLintLineAfterAnEarlierGreen: a Go project; go test
// ./... passes, then an edit, then one line whose first command fails so go test
// never starts, golangci-lint run && go test ./... (T67, the pm ruling 100 a;
// derived by the engineer, none run). The call's own post carries no note saying
// the gate exited on this run: go test never ran on it. The seam, its control
// and the note's words are those of T60 case 5. The post is logged whole, and
// the Stop's reading with it.
func TestVR_T67_Case3_PostOfTheLintLineAfterAnEarlierGreen(t *testing.T) {
	const what = "an earlier green go test ./..., an edit, then golangci-lint run && go test ./... failing in lint, so go test never starts"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		vrSeamCarriesTheNote(t, h)
		x, post := vrPostOf(t, h, vrGoLintLine, vrGoLintText)
		t.Logf("the post of the line prints %q", string(post))
		v, line := x.stop("s")
		x.show("s", v, line)
		t.Run("post-carries-no-regression-note", func(t *testing.T) { vrNoRegressionNote(t, post, what) })
	})
}

// TestVR_T67_Case4_FirstStepOnNoListFailsBeforeGoTest: a Go project; an edit,
// then one line whose first step is on no list and fails, cd missing && go test
// ./... (the pm ruling 119 of 8:23 PM 12-02: wanted with the later set, with no
// landing condition; the plainest line of ruling 85). The predicates are case 1's
// and the arrangement is case 1's: the failure text is a representative cd
// complaint, with no runner summary and no FAIL word in it.
func TestVR_T67_Case4_FirstStepOnNoListFailsBeforeGoTest(t *testing.T) {
	const what = "cd missing fails, so go test never starts, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoCdLine, vrGoCdText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogLintGates(t, v)
		vrGoRows(t, v)
		vrHoldsGate(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", pkgs, vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "go test", what) })
		t.Run("no-gate-row-reads-red", func(t *testing.T) { vrTestGateNotRed(t, v, line, what) })
		t.Run("does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
		t.Run("next-prompt-note-names-package-a", func(t *testing.T) { vrNoteNamesPackage(t, h, pkgs, "a", what) })
	})
}
