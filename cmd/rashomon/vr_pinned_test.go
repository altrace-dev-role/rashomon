package main

import (
	"strings"
	"testing"
)

// The rows of the table that hold today (T01, T05, T06, T10 first case, T11,
// T20, T22, T23) and the rows whose line half holds today (T04). They pin the
// behaviour the fixes must keep: a fix that breaks one has made something
// worse than it was.

// vrNoFolderLine fails the row when line carries a platform (folder) line.
func vrNoFolderLine(t *testing.T, line, what string) {
	t.Helper()
	if strings.Contains(line, "platform:") {
		t.Errorf("%s: the end line carries a folder line; line:\n%s", what, line)
	}
}

// TestVR_T01_EditThenBareRunPasses: an edit, then pytest with no path, its
// exit status visible, passes (T01, any history, holds today): verified, no
// folder line, the stored record green. The report box on the same record is
// a separate row (T25). Break: leave a folder row open after a run that
// covers it.
func TestVR_T01_EditThenBareRunPasses(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		if !vrSaysVerified(line) || !strings.Contains(line, "passed after the last edit") {
			t.Errorf("history %q: want verified and the pass after the last edit; line:\n%s", h, line)
		}
		vrNoFolderLine(t, line, "edit then bare run")
		if !v.Snap.RecordGreen {
			t.Errorf("history %q: the stored record is not green after a passing run", h)
		}
	})
}

// TestVR_T04_EditThenPipedRunFails: an edit, then pytest with a path, piped to
// tail, fails: the call exits 0 and the output says it failed (T04, any
// history). The line half holds today: the failed run and its call on the
// line, with the read-from-output words, the record not green. The attention
// list half (RC-7) is a separate row.
func TestVR_T04_EditThenPipedRunFails(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/tests/test_core.py")
		x.bash("s", "python -m pytest tests -q | tail -5", vrFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrFailureNamed(t, line, "edit then piped failing run")
		vrNotVerified(t, line, "edit then piped failing run")
		if !strings.Contains(line, "read from its output") {
			t.Errorf("history %q: want the read-from-output words, the call exited 0; line:\n%s", h, line)
		}
		if v.Snap.RecordGreen {
			t.Errorf("history %q: the record is green after a failed run", h)
		}
	})
}

// TestVR_T05_EditNoRun: an edit and no run (T05, any history, holds today):
// the file edited and pytest not run after the last edit, the record not
// green.
func TestVR_T05_EditNoRun(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		v, line := x.stop("s")
		x.show("s", v, line)
		if !strings.Contains(line, "1 file edited") || !strings.Contains(line, "not run after the last edit") {
			t.Errorf("history %q: want 1 file edited and the run not after the last edit; line:\n%s", h, line)
		}
		vrNotVerified(t, line, "edit and no run")
		if v.Snap.RecordGreen {
			t.Errorf("history %q: the record is green with no run after the edit", h)
		}
	})
}

// TestVR_T06_EditPassEditAgain: an edit, a passing run, a second edit in a
// later call and no run after it (T06, any history, holds today): not run
// after the last edit, never verified.
func TestVR_T06_EditPassEditAgain(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.edit("s", x.cwd+"/app/handlers.py")
		v, line := x.stop("s")
		x.show("s", v, line)
		if !strings.Contains(line, "not run after the last edit") {
			t.Errorf("history %q: want the run not after the last edit; line:\n%s", h, line)
		}
		vrNotVerified(t, line, "second edit after the pass")
	})
}

// TestVR_T10_SameCallRunThenWrite: one call runs pytest, which passes, then
// writes after it in the same line (T10, any history), in three cases.
//
// Case 1, the write moves a file's bytes: never verified, since the write
// follows the run (holds today).
//
// Case 2, the write moves no byte (an append of nothing to a file that exists):
// the line is "verified", because "after the last edit" is a statement about the
// bytes the run read (the pm's ruling 9 of 4:47:45 PM 12-02, ruling 28), and no
// line under it says the check was not run since the edit. Two predicates, each
// its own subtest. FAILS at ede0f6e7 on the second: "verified" over "platform:
// pytest (tests) not run since the edit" (RC-1).
//
// Case 3, a print with one assert: the write after the run lands in a file git
// ignores, which decides nothing, and the line names that file (the table's
// words). The arrangement is real: the hook's own walk is asked, before the call
// and after it, whether it sets that file aside (vrGitIgnored).
func TestVR_T10_SameCallRunThenWrite(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		t.Run("the-write-moves-the-file", func(t *testing.T) {
			x := vrArranged(t, h)
			x.run("s", vrCall{tool: "Bash", input: lwBash("pytest && echo '# after' >> tests/test_core.py"), stdout: vrPass,
				effect: x.appends("tests/test_core.py", "\n# after\n")})
			v, line := x.stop("s")
			x.show("s", v, line)
			vrNotVerified(t, line, "the write moves the file")
		})
		t.Run("the-write-leaves-the-file-as-it-was", func(t *testing.T) {
			x := vrArranged(t, h)
			x.run("s", vrCall{tool: "Bash", input: lwBash("pytest && : >> tests/test_core.py"), stdout: vrPass})
			v, line := x.stop("s")
			x.show("s", v, line)
			t.Run("says-verified", func(t *testing.T) {
				if !vrSaysVerified(line) {
					t.Errorf("history %q: a write that moves no byte follows a passing run, and the line does not say verified; line:\n%s", h, line)
				}
			})
			t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) {
				vrNoNotRunLine(t, line, "a write that moves no byte after a passing run")
			})
		})
		t.Run("the-write-lands-in-a-git-ignored-file", func(t *testing.T) {
			knownOpen(t)
			x := vrArranged(t, h)
			x.vrGitIgnored(vrIgnoredFile)
			x.run("s", vrCall{tool: "Bash", input: lwBash("pytest && echo x >> " + vrIgnoredFile), stdout: vrPass,
				effect: x.appends(vrIgnoredFile, "x\n")})
			x.vrAsideHolds(vrIgnoredFile)
			v, line := x.stop("s")
			x.show("s", v, line)
			if !strings.Contains(line, vrIgnoredBase) {
				t.Errorf("history %q: a write after the run landed in a git-ignored file, and the line does not name it (%s); line:\n%s", h, vrIgnoredBase, line)
			}
		})
	})
}

// vrSiblingFails is the record of T11 and T12: a sibling file edited, then
// pytest in the sibling fails.
func vrSiblingFails(t *testing.T, h vrHistory) {
	x := vrArranged(t, h)
	x.edit("s", x.sibling+"/app/handlers.py")
	x.siblingRun("s", vrFail)
	v, line := x.stop("s")
	x.show("s", v, line)
	vrFailureNamed(t, line, "sibling edit and failing sibling run")
	vrNames(t, line, "sibling edit and failing sibling run")
	vrNotVerified(t, line, "sibling edit and failing sibling run")
	if v.Snap.RecordGreen {
		t.Errorf("history %q: the record is green after a failed run in the sibling", h)
	}
}

// TestVR_T11_SiblingEditFailsHistoryNone: edit a sibling file, then pytest in
// the sibling fails (T11, history none, holds today): the failed run on the
// line and where it is owed, the record not green.
func TestVR_T11_SiblingEditFailsHistoryNone(t *testing.T) {
	vrSiblingFails(t, vrNone)
}

// TestVR_T20_BothEditedHomeFails: both repositories edited, the home pytest
// fails, the sibling pytest passes (T20, any history, holds today): the
// failed run named, never verified.
func TestVR_T20_BothEditedHomeFails(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.edit("s", x.sibling+"/app/handlers.py")
		x.bashFail("s", vrHomeCmd, vrFail)
		x.siblingRun("s", vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrFailureNamed(t, line, "home fails, sibling passes")
		vrNotVerified(t, line, "home fails, sibling passes")
	})
}

// TestVR_T22_BothEditedBothPass: both repositories edited, both runs pass
// (T22, histories none and home established): verified in both, or the same
// words in both. The table notes that under home established the line names
// the home run only: that is logged, not asserted.
func TestVR_T22_BothEditedBothPass(t *testing.T) {
	lines := map[vrHistory]string{}
	for _, h := range []vrHistory{vrNone, vrHome} {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.edit("s", x.sibling+"/app/handlers.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.siblingRun("s", vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		lines[h] = line
	}
	verified := vrSaysVerified(lines[vrNone]) && vrSaysVerified(lines[vrHome])
	if !verified && lines[vrNone] != lines[vrHome] {
		t.Errorf("both runs pass: want verified in both histories or the same words in both; none:\n%s\nhome established:\n%s", lines[vrNone], lines[vrHome])
	}
}

// TestVR_T23_LaterTurnOnlyReads: an earlier turn left a run owed, and this
// turn only reads (T23, any history, holds today): no end line. The next
// prompt note naming the owed gate is a separate row.
func TestVR_T23_LaterTurnOnlyReads(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		v, line := x.stop("s")
		x.show("s", v, line)
		if line == "" {
			t.Fatalf("arrangement: the first turn, an edit and no run, printed no end line, so nothing is owed")
		}
		x.prompt = "p2"
		x.run("s", vrCall{tool: "Read", input: map[string]any{"file_path": x.cwd + "/app/core.py"}})
		v, line = x.stop("s")
		x.show("s", v, line)
		if line != "" {
			t.Errorf("history %q: a turn that only read printed an end line:\n%s", h, line)
		}
	})
}
