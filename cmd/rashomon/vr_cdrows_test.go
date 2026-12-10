package main

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rows of the pm rulings 125, 127, 128 and 129 about a line that starts with a
// cd: the T78 cd pair, the T82 pair (a failed cd before go build, and its twin)
// and the second leg of T67 case 4. They are derived rows, none run, and every
// one is required only from the commit of the card that keeps the start of a
// test, build or lint line (ruling 129): a FAIL before that commit is predicted
// and is not an arrangement finding. The texts are representative of a shell,
// the same kind as vrGoCdText, except the two capture texts of T78, which are
// the manager's capture byte for byte and are checked by sha16 as T78 checks
// them. No file of an earlier commit is edited: case 4 of T67 is committed with
// one leg, and this file adds its second as a test of its own.
//
// What is read, and by what. T78 cd pair (ruling 125, and ruling 128 item 5 for
// the go half): the pytest capture posted on cd tests && pytest, with tests
// there, and the go capture posted on cd a && go test ./..., with a there, each
// after an earlier green run of the same line and an edit; the gate reads red on
// its typed state and the call's own post carries the regression-location note.
// The control is the T78 control, moved to the bare line: a plain failing call
// on the bare command, after the same green run and edit, carries the note in
// this seam. The control is not moved onto the cd line, because the cd line is
// what the row measures: a cd line that carried no note would end the row as an
// arrangement and hide the finding. What the plain failing call on the cd line
// posts is logged, never asserted. T82 (ruling 128 item 5): an edit, then cd
// missing && go build ./..., where the cd fails and the build never starts: no
// line says the build failed, no reader names the build gate red, and the gate
// reads not known; the twin, cd a && go build ./... with a there and a compile
// error, reads red. T67 case 4, leg 2: cd missing/.. && go test ./..., wanting
// what case 4 wants.

const (
	vrCdPyLine       = "cd tests && pytest"
	vrCdGoTestLine   = "cd a && go test ./..."
	vrCdMissingBuild = "cd missing && go build ./..."
	vrCdThereBuild   = "cd a && go build ./..."
	vrCdDotDotLine   = "cd missing/.. && go test ./..."

	// The failure of a cd whose target is not there, as vrGoCdText has it, and
	// the compile error of package a, with no runner summary and no FAIL word.
	vrCdDotDotText = "(eval):cd:1: no such file or directory: missing/..\n"
	vrCdBuildError = "# " + vrGoPkg + "\n./a.go:3:23: undefined: G\n"
)

// vrT78RunCd is vrT78Run with the control moved to the bare line: the byte
// check of the capture, the control on the bare command, a log of what a plain
// failing call posts on the cd line, then the stopped run on the cd line, with
// the gate read on the Stop and the note read on the post.
func vrT78RunCd(t *testing.T, h vrHistory, s vrT78Shape, bare, what string) {
	t.Helper()
	vrNoteEnv(t)
	sum := sha256.Sum256([]byte(s.stderr))
	if got := hex.EncodeToString(sum[:])[:16]; got != s.sum {
		t.Fatalf("arrangement: the stderr text built here has sha16 %s and the manager's capture has %s, so the text is not the capture's", got, s.sum)
	}
	control := s
	control.command = bare
	_, plain := vrT78Post(t, h, control, "Exit code 1\n"+s.plainFail)
	t.Logf("control, a plain failing call on the bare line %q after the same green run and edit: the post prints %q", bare, string(plain))
	if !vrHasRegressionNote(plain) {
		t.Fatalf("arrangement: the post of a plain failing call on the bare line %q after an earlier green run and an edit of %s carries no regression-location note in this seam, so a row about the cd line's note would not separate the cd from the seam; it printed:\n%s", bare, s.edited, plain)
	}
	_, cdPlain := vrT78Post(t, h, s, "Exit code 1\n"+s.plainFail)
	t.Logf("a plain failing call on the cd line %q posts %q; it carries the note: %v (logged, not asserted)", s.command, string(cdPlain), vrHasRegressionNote(cdPlain))
	x, post := vrT78Post(t, h, s, "Exit code "+s.exit+"\n"+s.stderr)
	t.Logf("the post of the stopped run on %q prints %q; it says exited %s: %v", s.command, string(post), s.exit, strings.Contains(string(post), "exited "+s.exit))
	v, line := x.stop("s")
	x.show("s", v, line)
	vrSomeTestGateRed(t, v, line, what)
	if !vrHasRegressionNote(post) {
		t.Errorf("%s: the post of the stopped run carries no regression-location note; it printed:\n%s", what, post)
	}
}

// TestVR_T78_CdPair_BareRunnerBehindACdThatWorks: the T78 cd pair (the pm ruling
// 125; the go half now wants red, ruling 128 item 5), under both histories. The
// edit and the earlier green run are the T78 ones, on the cd line.
func TestVR_T78_CdPair_BareRunnerBehindACdThatWorks(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("pytest-behind-cd-tests-exit-4", func(t *testing.T) {
			vrT78RunCd(t, h, vrT78Shape{
				arrange:    vrArranged,
				command:    vrCdPyLine,
				green:      vrPass,
				edited:     "conftest.py",
				editedBody: vrT78ConftestBody,
				plainFail:  vrFail,
				stderr:     vrT78PyStderr,
				sum:        vrT78PySum,
				exit:       "4",
			}, vrHomeCmd, "an earlier green cd tests && pytest, an edit of conftest.py that breaks its import, then cd tests && pytest exiting 4 with no summary line")
		})
		t.Run("go-test-behind-cd-a-exit-1", func(t *testing.T) {
			vrT78RunCd(t, h, vrT78Shape{
				arrange:    vrGoArranged,
				command:    vrCdGoTestLine,
				green:      vrGoPass,
				edited:     "go.mod",
				editedBody: vrT78GoModBody,
				plainFail:  vrGoFail,
				stderr:     vrT78GoStderr,
				sum:        vrT78GoSum,
				exit:       "1",
			}, vrGoCmd, "an earlier green cd a && go test ./..., an edit that leaves go.mod unparsable, then cd a && go test ./... exiting 1 with no summary line")
		})
	})
}

// vrLogBuildGates logs each build-kind gate row of the Stop's snapshot with its
// typed state, reason and required bit, and how many there are. It asserts
// nothing.
func vrLogBuildGates(t *testing.T, v verify.StopView) {
	t.Helper()
	n := 0
	for _, g := range v.Snap.Gates {
		if g.Kind == "build" {
			n++
			t.Logf("build gate %s state=%s reason=%s required=%v", g.Gate, g.State, g.Reason, g.Required)
		}
	}
	t.Logf("build-kind gate rows in the snapshot: %d", n)
}

// vrBuildGatesNotRed fails the row when a build-kind gate of the Stop's
// snapshot reads red, on the typed state of the gate's row. A snapshot with no
// build gate passes this check; vrBuildGatesAre is the one that wants one.
func vrBuildGatesNotRed(t *testing.T, v verify.StopView, line, what string) {
	t.Helper()
	for _, g := range v.Snap.Gates {
		if g.Kind == "build" && g.State == verify.Red {
			t.Errorf("%s: build gate %s reads red (reason %s); line:\n%s", what, g.Gate, g.Reason, line)
		}
	}
}

// vrBuildGatesAre fails the row unless the snapshot holds a build-kind gate and
// every build-kind gate reads want on its typed state. The gate ids, kinds and
// states are named on a miss, never the last run, which holds pointers and
// which x.show has already logged.
func vrBuildGatesAre(t *testing.T, v verify.StopView, want verify.State, line, what string) {
	t.Helper()
	found := false
	for _, g := range v.Snap.Gates {
		if g.Kind != "build" {
			continue
		}
		found = true
		if g.State != want {
			t.Errorf("%s: build gate %s reads %s (reason %s), want %s; line:\n%s", what, g.Gate, g.State, g.Reason, want, line)
		}
	}
	if !found {
		ids := make([]string, 0, len(v.Snap.Gates))
		for _, g := range v.Snap.Gates {
			ids = append(ids, g.Gate+"/"+g.Kind+"/"+string(g.State))
		}
		t.Errorf("%s: the snapshot holds no build gate (gates, kinds and states: %v), want one reading %s; line:\n%s", what, ids, want, line)
	}
}

// TestVR_T82_CdMissingThenGoBuild: a Go project; an edit, then one line, cd
// missing && go build ./..., where the cd fails and the build never starts (T82,
// the pm ruling 128 item 5; derived, none run; required from the card's
// commit). No line says the build failed, no reader names the build gate red,
// and the gate reads not known. The end line, the gate rows and whether the end
// line says verified are logged. The line check is the widened one of the pm
// ruling 132 item d (the word failed, then the runner name before exited),
// because the build never starts here either.
func TestVR_T82_CdMissingThenGoBuild(t *testing.T) {
	const what = "an edit, then cd missing && go build ./..., the cd failing and the build never starting"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrCdMissingBuild, vrGoCdText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogBuildGates(t, v)
		vrHoldsGate(t, v)
		t.Logf("the end line says verified: %v", vrSaysVerified(line))
		t.Run("no-line-says-the-build-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "go build", what) })
		t.Run("no-build-gate-reads-red", func(t *testing.T) { vrBuildGatesNotRed(t, v, line, what) })
		t.Run("build-gate-reads-unknown", func(t *testing.T) { vrBuildGatesAre(t, v, verify.Unknown, line, what) })
	})
}

// TestVR_T82_Twin_CdThereThenGoBuildWithACompileError: the twin of T82. A Go
// project; an edit, then cd a && go build ./... with a there and a compile
// error, so the build started and failed. The build gate reads red on its typed
// state.
func TestVR_T82_Twin_CdThereThenGoBuildWithACompileError(t *testing.T) {
	const what = "an edit, then cd a && go build ./... with a there and a compile error"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrCdThereBuild, vrCdBuildError)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogBuildGates(t, v)
		vrHoldsGate(t, v)
		t.Run("build-gate-reads-red", func(t *testing.T) { vrBuildGatesAre(t, v, verify.Red, line, what) })
	})
}

// TestVR_T67_Case4_Leg2_CdMissingDotDotFailsBeforeGoTest: the second leg of T67
// case 4 (the pm ruling 128 item 5, wanting what case 4 wants). A Go project; an
// edit, then one line whose first step is a cd into a folder that is not there
// with a part after it, cd missing/.. && go test ./..., which fails at exit 1 in
// bash, zsh, sh and ksh and passes in dash (the pm measure of 10:10 PM 12-02, on
// this Mac). The arrangement and the predicates are case 4's. The subtest that
// reads the test gate is named for that, as the T60 case 4 one is since the pm
// ruling 126 item 4.
func TestVR_T67_Case4_Leg2_CdMissingDotDotFailsBeforeGoTest(t *testing.T) {
	const what = "cd missing/.. fails, so go test never starts, on one line"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrCdDotDotLine, vrCdDotDotText)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrLogLintGates(t, v)
		vrGoRows(t, v)
		vrHoldsGate(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v; the end line says verified: %v", pkgs, vrSaysVerified(line))
		t.Run("no-line-says-the-runner-failed", func(t *testing.T) { vrNoRunnerFailedLine(t, line, "go test", what) })
		t.Run("test-gate-row-does-not-read-red", func(t *testing.T) { vrTestGateNotRed(t, v, line, what) })
		t.Run("does-not-say-verified", func(t *testing.T) { vrNotVerified(t, line, what) })
		t.Run("next-prompt-note-names-package-a", func(t *testing.T) { vrNoteNamesPackage(t, h, pkgs, "a", what) })
	})
}
