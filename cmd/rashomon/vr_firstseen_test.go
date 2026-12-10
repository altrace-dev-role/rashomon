package main

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Part 8 rows T34, T35 and T45 of the table: a build or lint command seen for
// the first time, after an edit, in a repository whose project index already
// holds an established family. The index is one file per start folder, and a
// session that learned any family reads every other family as advisory
// (indexLearned, internal/verify/evaluate.go), so a first-seen command that
// fails is a row nobody reads: the director derived that from the code, and
// the rows below make the product say whether it is so.

// vrFirstSeen is the lint command a row runs for the first time. It is no
// test command and no command the home work tree declares or infers, and the
// classifier reads it as a lint runner (internal/shape/masked.go).
const vrFirstSeen = "ruff check app"

// vrFirstSeenPiped is the same command with its exit status hidden by a pipe.
const vrFirstSeenPiped = "ruff check app | tail -5"

// vrLintFail is what ruff prints for one finding.
const vrLintFail = "app/core.py:1:1: F401 `os` imported but unused\nFound 1 error.\n"

// vrLastRunnerKind is the runner kind the classifier gave the last Bash call
// of session, "-" for none. A row about a first-seen build or lint command
// passes for nothing where the classifier reads the command as no runner at
// all, so each row fails as an arrangement then.
func (x *vrFx) vrLastRunnerKind(session string) string {
	x.t.Helper()
	run, err := digest.ReadRun(x.st, session)
	if err != nil {
		x.t.Fatal(err)
	}
	for i := len(run.Declarations) - 1; i >= 0; i-- {
		if d := &run.Declarations[i]; d.ToolName == "Bash" {
			return vrDeref(d.Shape.RunnerKind)
		}
	}
	return "-"
}

// vrFailedLintNamed fails the row unless line names the failed lint run: the
// command, that it exited non-zero, and the call it was, in one clause.
func vrFailedLintNamed(t *testing.T, line, what string) {
	t.Helper()
	if !vrNamesFailedLint(line) {
		t.Errorf("%s: the end line does not name the failed lint run (ruff) and its call in one clause; line:\n%s", what, line)
	}
}

// TestVR_T34_FirstSeenLintFailsAfterPass: one repository with its test
// command established; an edit, pytest passes, then a lint command seen for
// the first time fails after the edit (T34, home established, FAILS today if
// the red row is dropped): the failed run is named, so the line is never
// verified alone.
func TestVR_T34_FirstSeenLintFailsAfterPass(t *testing.T) {
	x := vrArranged(t, vrHome)
	x.edit("s", x.cwd+"/app/core.py")
	x.bash("s", vrHomeCmd, vrPass)
	x.bashFail("s", vrFirstSeen, vrLintFail)
	v, line := x.stop("s")
	x.show("s", v, line)
	if k := x.vrLastRunnerKind("s"); k == "-" {
		t.Fatalf("arrangement: the classifier read %q as no runner, so it is no build or lint command", vrFirstSeen)
	}
	vrFailedLintNamed(t, line, "first-seen lint fails after a pass")
}

// vrSiblingHistoryHome is a home work tree whose index was built by two
// earlier sessions started in it, each running the sibling's test command
// once and ending in a Stop, as the table's T35 has it. python makes the home
// work tree a Python project, so pytest is the inferred gate; without it the
// home work tree holds a source file and no manifest, so no gate is declared
// or inferred there.
func vrSiblingHistoryHome(t *testing.T, python bool) *vrFx {
	t.Helper()
	x := newVR(t)
	vrPython(t, x.sibling)
	if python {
		vrPython(t, x.cwd)
		x.vrPyIndex()
	} else {
		x.file("app/core.py", "x = 1\n")
	}
	for _, s := range []string{"history-1", "history-2"} {
		x.cover(s)
		x.prompt = "ph-" + s
		x.siblingRun(s, vrPass)
		x.stop(s)
	}
	x.prompt = "p1"
	idx, err := verify.ReadIndex(verify.IndexPath(x.st.Root(), baseline.Key(x.cwd)))
	if err != nil || idx == nil {
		t.Fatalf("history arrangement: the project index does not read: %v", err)
	}
	if len(idx.Entries) != 1 || idx.Entries[0].Sessions != 2 || !idx.Required(idx.Entries[0].Family, x.now.UnixMilli()) {
		t.Fatalf("history arrangement: want one family, the sibling's, with 2 sessions that the index requires, got %+v", idx.Entries)
	}
	return x
}

// TestVR_T35_FirstSeenHomeFailsWithSiblingHistory: two earlier sessions
// started in the home repository each ran the same sibling test command; this
// session a home edit, then a home command seen for the first time fails
// (T35, FAILS today if the index takes the sibling's family as the
// established one): the failed home run is named, never the no-gate line.
//
// The table's ruling 36 makes the row two cases, one subtest per predicate.
// Case 1, the home holds a Python manifest: the failed run is named on the line
// beside the inferred check's not-run state, and the no-gate line never prints
// (fails today). Case 2, the home holds no manifest: the failed run is named and
// the no-gate line never prints. Nothing is asserted on the words that follow
// the failed run's clause in case 2 until the withdrawn "advisory only" wording
// is replaced (ruling 15).
func TestVR_T35_FirstSeenHomeFailsWithSiblingHistory(t *testing.T) {
	for _, python := range []bool{false, true} {
		name := "home=no-manifest"
		if python {
			name = "home=python-project"
		}
		t.Run(name, func(t *testing.T) {
			x := vrSiblingHistoryHome(t, python)
			x.edit("s", x.cwd+"/app/core.py")
			x.bashFail("s", vrFirstSeen, vrLintFail)
			v, line := x.stop("s")
			x.show("s", v, line)
			if k := x.vrLastRunnerKind("s"); k == "-" {
				t.Fatalf("arrangement: the classifier read %q as no runner, so it is no build or lint command", vrFirstSeen)
			}
			t.Run("failed-home-run-named", func(t *testing.T) {
				vrFailedLintNamed(t, line, "first-seen home command fails")
			})
			t.Run("not-the-no-gate-line", func(t *testing.T) {
				if strings.Contains(line, "no known test or build applies") {
					t.Errorf("the end line is the no-gate line although a home run failed; line:\n%s", line)
				}
			})
			if python {
				// Beside the failed run, the line keeps the inferred check's own
				// state: pytest was not run after the edit.
				t.Run("inferred-check-not-run-state-beside-it", func(t *testing.T) {
					if !vrKeepsPytestNotRun(line) {
						t.Errorf("the end line does not keep the inferred check's not-run state (pytest not run); line:\n%s", line)
					}
				})
			}
		})
	}
}

// vrKeepsPytestNotRun is true when one clause of line says pytest was not run:
// "1 file edited, pytest not run after the last edit." or "platform: pytest
// (app) not run since the edit". Another check's "not run" in the clause after
// a failed pytest run ("pytest exited 1 ... (call 4); ruff check not run since.")
// is not pytest's.
func vrKeepsPytestNotRun(line string) bool {
	return vrClauseHolds(line, vrContains("pytest"), vrContains("not run"))
}

// TestVR_T45_FirstSeenLintMaskedAfterPass: one repository with a test command
// that is declared or inferred; an edit, that command passes, then a lint
// command seen for the first time runs after the edit with its exit status
// hidden by a pipe (T45, none and home established): the same line on both
// histories. Known open in step 1 (ruling 17): on none the first-seen command
// is owed and takes the row, on home established it says nothing.
func TestVR_T45_FirstSeenLintMaskedAfterPass(t *testing.T) {
	lines := map[vrHistory]string{}
	for _, h := range []vrHistory{vrNone, vrHome} {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.bash("s", vrFirstSeenPiped, "checked 3 files\n")
		v, line := x.stop("s")
		x.show("s", v, line)
		if k := x.vrLastRunnerKind("s"); k == "-" {
			t.Fatalf("arrangement: the classifier read %q as no runner, so it is no build or lint command", vrFirstSeenPiped)
		}
		lines[h] = strings.ReplaceAll(line, x.cwd, "HOME")
	}
	t.Run("same-line-on-both-histories", func(t *testing.T) {
		if lines[vrNone] != lines[vrHome] {
			t.Errorf("a first-seen lint command with its status hidden: want the same line on both histories; none:\n%s\nhome established:\n%s", lines[vrNone], lines[vrHome])
		}
	})
	// Ruling 37: so that a later commit cannot settle on the wrong line, the
	// line both histories print credits the pytest pass by name. By the end
	// state of ruling 17 that line is "verified - pytest passed after the
	// last edit." (derived from the ruling's words; nothing is built).
	for _, h := range []vrHistory{vrNone, vrHome} {
		t.Run("line-credits-the-pytest-pass-by-name-history-"+strings.ReplaceAll(string(h), " ", "-"), func(t *testing.T) {
			line := lines[h]
			if !vrSaysVerified(line) || !strings.Contains(line, "pytest") || !strings.Contains(line, "passed") {
				t.Errorf("history %q: the end line does not credit the pytest pass by name; line:\n%s", string(h), line)
			}
		})
	}
}
