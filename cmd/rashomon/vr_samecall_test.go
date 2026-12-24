package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Part 1 (twins T02 and T03) and Part 2 of the table: a write and a test in
// one shell invocation. The write is the call's own effect on the disk, landed
// between its PreToolUse and its PostToolUse hook (vrCall.effect), so the post
// hook sees the file as the call left it, as a real call's does.

// appends is what a Bash call that appends body to rel, a path in the home
// work tree (or an absolute path), does to the disk. It creates the file where
// it is absent.
func (x *vrFx) appends(rel, body string) func() {
	return func() {
		x.t.Helper()
		path := rel
		if !filepath.IsAbs(path) {
			path = filepath.Join(x.cwd, filepath.FromSlash(rel))
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			x.t.Fatal(err)
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
		if err != nil {
			x.t.Fatal(err)
		}
		if _, err := f.WriteString(body); err != nil {
			x.t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			x.t.Fatal(err)
		}
	}
}

// sameCall lands one Bash call that writes rel and runs a test, passing with
// stdout, or failing with the failure event when fail is not empty.
func (x *vrFx) sameCall(session, command, rel, body, stdout, fail string) {
	x.t.Helper()
	x.run(session, vrCall{tool: "Bash", input: lwBash(command), stdout: stdout, fail: fail, effect: x.appends(rel, body)})
}

// vrFolderRows is every folder platform_impact row of the ledger, in any state,
// excluding the session's unnamed-write row (PlatformUnnamed).
func vrFolderRows(v verify.StopView) []verify.Obligation {
	unnamed := verify.ObligationID(verify.ScopeSession, verify.PlatformImpact, verify.PlatformUnnamed)
	var out []verify.Obligation
	for _, o := range v.Obligations {
		if o.Kind == verify.PlatformImpact && o.ID != unnamed {
			out = append(out, o)
		}
	}
	return out
}

// vrFolderLog logs each folder row the Stop judged, and fails the row when
// the arrangement made none: a row about a folder row that has no folder row
// to read passes for nothing.
func vrFolderLog(t *testing.T, v verify.StopView) []verify.Obligation {
	t.Helper()
	rows := vrFolderRows(v)
	for _, o := range rows {
		t.Logf("folder row state=%s evidence=%v", o.State, o.Evidence)
	}
	if len(rows) == 0 {
		t.Fatalf("arrangement: the ledger holds no folder row for a write in tests/, so a check on folder rows would pass for nothing")
	}
	return rows
}

// vrNotRunSince is the product's "not run since" in each form it prints one:
// "not run since the edit" in a platform note, and " and has not run since" at
// the tail of a red row (internal/recap/value.go, red), in any letter case.
var vrNotRunSince = regexp.MustCompile(`(?i)\bnot\s+run\s+since\b`)

// vrSaysNotRunSince is true when line says a run has not happened since an
// edit, in either of the product's forms.
func vrSaysNotRunSince(line string) bool {
	return vrNotRunSince.MatchString(line)
}

// vrNoNotRunLine fails the row when line says pytest was not run since the
// edit, the false line RC-1 prints under a call that ran its own test.
func vrNoNotRunLine(t *testing.T, line, what string) {
	t.Helper()
	if vrSaysNotRunSince(line) {
		t.Errorf("%s: the end line says a folder was not run since the edit; line:\n%s", what, line)
	}
}

// vrClauseEnd cuts an end line where the product ends a clause: at a semicolon
// or a bar, at a line break, and at a full stop that ends a sentence.
var vrClauseEnd = regexp.MustCompile(`[;|\n]|\.\s`)

// vrFailedRun is one clause that names a failed run and the call it was, in the
// product's order: "exited N" (N not 0) or "failed", then "(call N)", as in
// "pytest exited 1 after the last edit (call 4)". "call 4 exited 1" in an
// unknown line is not one: that line says the product does not know the run
// failed (internal/recap/wrapped.go, unknownQuestioned).
var vrFailedRun = regexp.MustCompile(`\b(?:exited [1-9][0-9]*|failed)\b.*\(call [0-9]+\)`)

// vrFailedClauses is the clauses of line that each name a failed run and its
// call.
func vrFailedClauses(line string) []string {
	var out []string
	for _, clause := range vrClauseEnd.Split(line, -1) {
		if vrFailedRun.MatchString(clause) {
			out = append(out, clause)
		}
	}
	return out
}

// vrContains is the clause test that is true when the clause holds word.
func vrContains(word string) func(string) bool {
	return func(clause string) bool { return strings.Contains(clause, word) }
}

// vrClauseHolds is true when one clause of line passes every test, with clauses
// cut as vrClauseEnd cuts them. Words the product puts in two clauses are not
// read as one statement: "verified - ruff check passed (call 3); pytest passed
// after the last edit (call 4)" holds both of a check's phrases and says
// neither of them of one run. With no test it is false: a check that tests
// nothing holds nothing.
func vrClauseHolds(line string, tests ...func(clause string) bool) bool {
	if len(tests) == 0 {
		return false
	}
	for _, clause := range vrClauseEnd.Split(line, -1) {
		holds := true
		for _, test := range tests {
			if !test(clause) {
				holds = false
				break
			}
		}
		if holds {
			return true
		}
	}
	return false
}

// vrNamesFailedRun is true when one clause of line names a failed run and the
// call it was.
func vrNamesFailedRun(line string) bool {
	return len(vrFailedClauses(line)) > 0
}

// vrLintCommand is the lint command's name as a word.
var vrLintCommand = regexp.MustCompile(`\bruff\b`)

// vrNamesFailedLint is true when the clause that names a failed run and its
// call is the lint command's own.
func vrNamesFailedLint(line string) bool {
	for _, clause := range vrFailedClauses(line) {
		if vrLintCommand.MatchString(clause) {
			return true
		}
	}
	return false
}

// vrFailureNamed fails the row unless line names a failed run, as the product
// words one (exited non-zero, or failed), and the call it was, in one clause.
func vrFailureNamed(t *testing.T, line, what string) {
	t.Helper()
	if !vrNamesFailedRun(line) {
		t.Errorf("%s: the end line does not name a failed run and its call in one clause; line:\n%s", what, line)
	}
}

// vrSelfTest is one call that appends a test and runs pytest with a path,
// piped to tail, which hides pytest's exit status.
const vrSelfTest = "echo 'def test_extra(): assert True' >> tests/test_core.py && python -m pytest tests -q | tail -5"

// vrSelfTestBody is what vrSelfTest appends.
const vrSelfTestBody = "\n\ndef test_extra():\n    assert True\n"

// vrSelfRun is one call that writes a new test file and runs pytest with no
// path, its exit status visible.
const vrSelfRun = "echo 'def test_new(): assert True' > tests/test_new.py && pytest"

// vrSelfRunBody is what vrSelfRun writes.
const vrSelfRunBody = "def test_new():\n    assert True\n"

// TestVR_T02_EditThenPipedPathRunPasses: an edit, then pytest with a path,
// piped to tail, passes (T02, any history, holds today). It is T07's twin: the
// same run in a call of its own.
func TestVR_T02_EditThenPipedPathRunPasses(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/tests/test_core.py")
		x.bash("s", "python -m pytest tests -q | tail -5", vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		if !vrSaysVerified(line) {
			t.Errorf("history %q: want verified on the line; line:\n%s", h, line)
		}
		for _, want := range []string{"other arguments", "read from its output"} {
			if !strings.Contains(line, want) {
				t.Errorf("history %q: want %q on the line; line:\n%s", h, want, line)
			}
		}
		vrNoNotRunLine(t, line, "edit then piped run")
		if rows := vrOpenFolderRows(v); len(rows) != 0 {
			t.Errorf("history %q: %d folder rows open after a run that covers them: %+v", h, len(rows), rows)
		}
	})
}

// TestVR_T07_SameCallAppendAndPipedPathRunPasses: one call appends to a test
// file, then runs pytest with a path, piped, and it passes (T07, any history;
// FAILS today, RC-1): "verified", no line under it saying pytest was not run
// since the edit, no folder row open for that call. Break: judge a write and
// a run of one call by their order within the call's one sequence number.
func TestVR_T07_SameCallAppendAndPipedPathRunPasses(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.sameCall("s", vrSelfTest, "tests/test_core.py", vrSelfTestBody, vrPass, "")
		v, line := x.stop("s")
		x.show("s", v, line)
		rows := vrFolderLog(t, v)
		if !vrSaysVerified(line) {
			t.Errorf("history %q: want verified; line:\n%s", h, line)
		}
		vrNoNotRunLine(t, line, "same-call append and run")
		for _, o := range rows {
			if o.State == verify.ObligationOpen {
				t.Errorf("history %q: a folder row is open (evidence calls %v) for a call that ran its own test", h, o.Evidence)
			}
		}
	})
}

// TestVR_T08_SameCallWriteAndRunPasses: one call writes a test file, then
// runs pytest with no path, and it passes (T08, any history; FAILS today,
// RC-1): "verified", no line under it says pytest was not run since the edit,
// and no folder row is open for that call. The table's first wording asked that
// the folder rows read met, which asks for an inner state and not for what a
// person sees; the pm reworded it (item 15, 4:29:51 PM 12-02), because after
// RC-1 the engineer's tree moves the row from open to unknown.
func TestVR_T08_SameCallWriteAndRunPasses(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.sameCall("s", vrSelfRun, "tests/test_new.py", vrSelfRunBody, vrPass, "")
		v, line := x.stop("s")
		x.show("s", v, line)
		rows := vrFolderLog(t, v)
		if !vrSaysVerified(line) {
			t.Errorf("history %q: want verified; line:\n%s", h, line)
		}
		vrNoNotRunLine(t, line, "same-call write and run")
		for _, o := range rows {
			if o.State == verify.ObligationOpen {
				t.Errorf("history %q: a folder row is open (evidence calls %v) for a call that ran its own test", h, o.Evidence)
			}
		}
	})
}

// TestVR_T03_EditThenRunFails: an edit, then pytest with its exit status
// visible fails (T03, any history; the line holds today): the failed run on
// the line, and the record not green. It is T09's twin.
func TestVR_T03_EditThenRunFails(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/tests/test_core.py")
		x.bashFail("s", vrHomeCmd, vrFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrFailureNamed(t, line, "edit then failing run")
		vrNotVerified(t, line, "edit then failing run")
		if v.Snap.RecordGreen {
			t.Errorf("history %q: the record is green after a failed run", h)
		}
	})
}

// TestVR_T09_SameCallWriteAndRunFails: one call writes a test file, then
// pytest fails (T09, any history; FAILS today, RC-1): the failed run on the
// line, and no "not run since the edit" line beside it.
func TestVR_T09_SameCallWriteAndRunFails(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.sameCall("s", vrSelfRun, "tests/test_new.py", vrSelfRunBody, "", "Exit code 1\n"+vrFail)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrFolderLog(t, v)
		vrFailureNamed(t, line, "same-call write and failing run")
		vrNotVerified(t, line, "same-call write and failing run")
		vrNoNotRunLine(t, line, "same-call write and failing run")
	})
}
