package main

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Rows T55 to T59 (joined the table by the pm's ruling 63 of 6:08 PM 12-02, on
// the director's input of 6:07 PM about the RC-1 fix). All are Go, both
// histories, on the Go arrangement of T30 and T31, and the ruling says that
// today they are not evaluated (derived, none run). They are the later-call and
// mixed-order forms of T30 and T31: the edit is a call of its own, and what
// follows it is one or two go test runs whose lines are of two kinds.
//
// A bare line (go test ./... and go test ./a) is one the judge can place as a
// run that tested package a, a proven cover; a compound line (cd . && go test
// ./...) is one whose words the record cannot match, so it cannot be said to
// have tested the package: an unknown cover (internal/verify/platform_cover.go).
// The ruling's own words are the predicates: the end line names the failed run;
// the note names the package; the row reads met, or never reads met; no line
// says not run since the edit. T55 asserts that the note names exactly package
// a and no other, the form of ruling 47, accepted by ruling 69; T58 and T59
// assert that package a is named and nothing about another package (ruling 69).
// Where a row does not assert the end line, it is logged.
//
// Each row logs the classifier's reading of each call (x.show), and vrGoRows
// fails the row as an arrangement unless the platform read gave package a as
// one family with known facts and a test file and the ledger holds its one
// folder row. Break: let a run of unknown cover that did not pass decide the
// folder row, so the note loses a package that is still owed, or let a later
// unknown run undo a proven cover.

const (
	// vrGoLaterRun is a compound line, so no cover can be proved for it.
	vrGoLaterRun = "cd . && go test ./..."
	// vrGoAloneCmd is a bare line that names package a alone.
	vrGoAloneCmd = "go test ./a"
)

// vrGoEdited is the Go project under h with a test file written in package a
// and the edit of it landed as a call of its own, before any run.
func vrGoEdited(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := vrGoArranged(t, h)
	x.edit("s", x.file("a/b_test.go", vrGoSelfBody))
	return x
}

// vrNotePackage fails the row unless the packages the next prompt's note names
// are exactly package a.
func vrNotePackage(t *testing.T, h vrHistory, pkgs []string, what string) {
	t.Helper()
	if len(pkgs) != 1 || pkgs[0] != "a" {
		t.Errorf("history %q: %s: the next prompt's note names %v; want exactly [a]", h, what, pkgs)
	}
}

// vrNoteNamesA fails the row unless package a is among the packages the next
// prompt's note names. It says nothing of another package (ruling 69 for T59;
// the table words T58 the same way).
func vrNoteNamesA(t *testing.T, h vrHistory, pkgs []string, what string) {
	t.Helper()
	for _, p := range pkgs {
		if p == "a" {
			return
		}
	}
	t.Errorf("history %q: %s: the next prompt's note names %v; want package a among them", h, what, pkgs)
}

// TestVR_T55_LaterCallCompoundGoRunFails: the edit, then a later call whose
// compound line fails (T55, ruling 63). The end line names the failed run; no
// line says not run since the edit; the note names the package.
func TestVR_T55_LaterCallCompoundGoRunFails(t *testing.T) {
	const what = "later-call compound go test after an edit"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoLaterRun, vrGoFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("names-the-failed-run", func(t *testing.T) { vrFailureNamed(t, line, what) })
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-package-a-and-no-other", func(t *testing.T) { vrNotePackage(t, h, pkgs, what) })
	})
}

// TestVR_T56_GreenProvenCoverThenFailedUnknownCover: the edit, go test ./a
// alone passes, then a compound go test line with no write stage fails (T56,
// ruling 63, in the words of the table). The package's row never reads met; the
// note names no package, since a proven cover passed after the edit; no line says
// not run since the edit. The end line is logged. A later run that the record
// cannot tie to the package may have failed it, so the earlier pass does not make
// the row met; and the row is not owed either, so the note names nothing. The row
// is a guard through the RC-1 fix: it holds as the ruling words it, and a fix
// that ignores the later run would turn the row met and fail it.
func TestVR_T56_GreenProvenCoverThenFailedUnknownCover(t *testing.T) {
	const what = "a passing go test ./a, then a failed compound go test"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bash("s", vrGoAloneCmd, vrGoPass)
		x.bashFail("s", vrGoLaterRun, vrGoFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		rows := vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("folder-row-never-reads-met", func(t *testing.T) {
			if rows[0].State == verify.ObligationMet {
				t.Errorf("history %q: %s: the folder row reads met (evidence calls %v); line:\n%s", h, what, rows[0].Evidence, line)
			}
		})
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-no-package", func(t *testing.T) {
			if len(pkgs) != 0 {
				t.Errorf("history %q: %s: the next prompt's note names %v as owed; want none", h, what, pkgs)
			}
		})
	})
}

// TestVR_T57_FailedUnknownCoverThenGreenProvenCover: the edit, a compound go
// test line fails, then go test ./a alone passes (T57, ruling 63, in the words of
// the table). The row reads met; the note names no package; no line says not run
// since the edit. The end line is logged, not asserted.
func TestVR_T57_FailedUnknownCoverThenGreenProvenCover(t *testing.T) {
	const what = "failed compound go test, then a passing go test ./a"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoLaterRun, vrGoFail)
		x.bash("s", vrGoAloneCmd, vrGoPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		rows := vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("folder-row-reads-met", func(t *testing.T) {
			if rows[0].State != verify.ObligationMet {
				t.Errorf("history %q: %s: the folder row reads %s (evidence calls %v); want met; line:\n%s", h, what, rows[0].State, rows[0].Evidence, line)
			}
		})
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-no-package", func(t *testing.T) {
			if len(pkgs) != 0 {
				t.Errorf("history %q: %s: the next prompt's note names %v as owed; want none", h, what, pkgs)
			}
		})
	})
}

// TestVR_T58_FailedAloneCoverThenFailedUnknownCover: the edit, a failed cover
// of the package alone (go test ./a), then a failed run of unknown cover (T58,
// ruling 63). The note names the package, which the row asserts as package a
// among the packages named; no line says not run since the edit. The end line is
// logged.
func TestVR_T58_FailedAloneCoverThenFailedUnknownCover(t *testing.T) {
	const what = "failed go test ./a, then a failed compound go test"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoAloneCmd, vrGoFail)
		x.bashFail("s", vrGoLaterRun, vrGoFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-package-a", func(t *testing.T) { vrNoteNamesA(t, h, pkgs, what) })
	})
}

// TestVR_T59_LaterCallBareGoTestFails: the edit, then a later call whose bare
// go test ./... fails (T59, ruling 63). The end line names the failed run; no
// line says not run since the edit; the note names package a, and the row says
// nothing about another package (ruling 69). The table words the line as over
// several packages; the module of the fixture has one, and the pattern ./... is
// what the judge reads as a cover of the package among others (platform_cover.go,
// coverMany), so the same branch is taken. A module of several packages is not
// built.
func TestVR_T59_LaterCallBareGoTestFails(t *testing.T) {
	const what = "later-call bare go test ./... after an edit"
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrGoEdited(t, h)
		x.bashFail("s", vrGoCmd, vrGoFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrGoRows(t, v)
		pkgs := owedNote(v, nil).Packages
		t.Logf("the next prompt's note names packages %v", pkgs)
		t.Run("names-the-failed-run", func(t *testing.T) { vrFailureNamed(t, line, what) })
		t.Run("no-line-says-not-run-since-the-edit", func(t *testing.T) { vrNoNotRunLine(t, line, what) })
		t.Run("next-prompt-note-names-package-a", func(t *testing.T) { vrNoteNamesA(t, h, pkgs, what) })
	})
}
