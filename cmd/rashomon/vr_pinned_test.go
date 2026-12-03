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
// writes after it in the same line (T10, any history): never verified, since
// the write follows the run. The first case moves a file's bytes, which holds
// today; the second leaves the file as it was, which the table did not
// evaluate (FAILS today in the same-call tie of RC-1: verified, and a folder
// not run since the edit, on one line). The second case pins only that the
// line does not contradict itself; the verdict is the pm's ruling.
func TestVR_T10_SameCallRunThenWrite(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		for _, c := range []struct {
			name    string
			command string
			moves   bool
		}{
			{"the write moves the file", "pytest && echo '# after' >> tests/test_core.py", true},
			{"the write leaves the file as it was", "pytest && : >> tests/test_core.py", false},
		} {
			t.Run(strings.ReplaceAll(c.name, " ", "-"), func(t *testing.T) {
				x := vrArranged(t, h)
				call := vrCall{tool: "Bash", input: lwBash(c.command), stdout: vrPass}
				if c.moves {
					call.effect = x.appends("tests/test_core.py", "\n# after\n")
				}
				x.run("s", call)
				v, line := x.stop("s")
				x.show("s", v, line)
				if c.moves {
					vrNotVerified(t, line, c.name)
					return
				}
				// The table gave no verdict for a write that moves no bytes, so
				// whether "verified" is right is the pm's ruling (asked 12-02).
				// What no ruling can make right is a line that says verified and
				// beside it that the folder was not run since the edit: the two
				// lines contradict each other (the same-call tie of RC-1).
				if vrSaysVerified(line) && strings.Contains(line, "not run since the edit") {
					t.Errorf("%s: the end line says verified and also that a folder was not run since the edit; line:\n%s", c.name, line)
				}
			})
		}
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
