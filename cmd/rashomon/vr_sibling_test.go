package main

import (
	"regexp"
	"testing"
)

// Parts 3 and 4 of the table: an edit in the sibling repository, alone or
// beside one in the home repository. A sibling call is an Edit by absolute
// path and a Bash line that cds into the sibling, with the hook payload still
// naming the home work tree, as a real session that started in the home
// repository records it.

// vrArranged is a Python home work tree with its graph index, a Python
// sibling work tree, and history h.
func vrArranged(t *testing.T, h vrHistory) *vrFx {
	t.Helper()
	x := newVR(t)
	vrPython(t, x.cwd)
	vrPython(t, x.sibling)
	x.vrPyIndex()
	x.establish(h)
	return x
}

// siblingRun is the line a session runs in the sibling repository: a cd into
// it, then pytest with a path, piped to tail, which hides pytest's exit
// status.
func (x *vrFx) siblingRun(session, output string) {
	x.t.Helper()
	x.bash(session, "cd "+x.sibling+" && python -m pytest tests -q | tail -5", output)
}

// vrSiblingName is the sibling repository's name as a whole name, not as a
// part of a longer one: "sibling-repository", "old-sibling-repo",
// "sibling-repo-2" and "sibling-repo.bak" do not name it.
var vrSiblingName = regexp.MustCompile(`(?:^|[^A-Za-z0-9_.-])sibling-repo(?:$|[^A-Za-z0-9_.-]|\.(?:$|[^A-Za-z0-9_]))`)

// vrNamesSibling is true when line names the sibling repository.
func vrNamesSibling(line string) bool {
	return vrSiblingName.MatchString(line)
}

// vrNames fails the row unless line names the sibling repository.
func vrNames(t *testing.T, line, what string) {
	t.Helper()
	if !vrNamesSibling(line) {
		t.Errorf("%s: the end line does not name the sibling repository (sibling-repo); line:\n%s", what, line)
	}
}

// vrVerifiedWord is "verified" as a word, in any letter case, with the negation
// the product may put before it in group 1: "not verified", "not be verified",
// "not been verified". "unverified" has no word boundary before "verified", so
// it does not match, and it says the opposite.
var vrVerifiedWord = regexp.MustCompile(`(?i)\b(not\s+(?:be\s+|been\s+)?)?verified\b`)

// vrSaysVerified is true when line says the work is verified: some "verified"
// on it is not negated. A fixed product may print "not verified" (the pm's T24
// wording allows it), so a negated word is not the word: otherwise a negative
// check would fail on the right answer and a positive one would pass on the
// wrong one.
func vrSaysVerified(line string) bool {
	for _, found := range vrVerifiedWord.FindAllStringSubmatch(line, -1) {
		if found[1] == "" {
			return true
		}
	}
	return false
}

// vrSaysNotVerified is true when line says the work is not verified: some
// "verified" on it carries the negation vrVerifiedWord captures in group 1
// ("not verified", "not be verified", "not been verified", in any letter case).
func vrSaysNotVerified(line string) bool {
	for _, found := range vrVerifiedWord.FindAllStringSubmatch(line, -1) {
		if found[1] != "" {
			return true
		}
	}
	return false
}

// vrNotVerified fails the row when line says verified.
func vrNotVerified(t *testing.T, line, what string) {
	t.Helper()
	if vrSaysVerified(line) {
		t.Errorf("%s: the end line says verified; line:\n%s", what, line)
	}
}

// TestVR_T13_SiblingEditAndPassHistoryNone: edit a sibling file, then pytest
// in the sibling passes: the pass after the last edit there is stated in the
// line's leading clause, with the sibling named on the line (T13). The words
// are the ruled ones of ruling 191 item 2, read from the leading clause under
// ruling 200 item 2, so the row reads red on a product that still prints the
// older words, as today's does, and holds on one that prints the ruled ones.
// Break: judge the sibling's run by no gate at all.
func TestVR_T13_SiblingEditAndPassHistoryNone(t *testing.T) {
	vrSiblingPass(t, vrNone)
}

// TestVR_T14_SiblingEditAndPassHomeEstablished: the same record as T13 with
// the home test command established: the same verdict word and the same
// words as T13, read from the same leading clause, whatever the home index
// holds (T14, FAILS today, RC-4: "no known test or build applies to these
// files"; ruling 191 item 2, ruling 200 item 2). Break:
// make a command first seen drop out of every reader once the project has an
// established one.
func TestVR_T14_SiblingEditAndPassHomeEstablished(t *testing.T) {
	vrSiblingPass(t, vrHome)
}

// vrSiblingPassLine is true when the leading clause of line says the work is
// verified, says the pass came "after the last edit there" and names the
// sibling repository: the words the pm ruled for a pass in a
// repository other than the one the session started in (ruling 191 item 2),
// "verified - python -m pytest passed in 'sibling-repo' after the last edit
// there (read from its output; ...)". The leading clause is cut as vrClauseEnd
// cuts a clause, and it is the clause the verdict is read from because a failed
// check anywhere on the line leads it, worst first: a line that opens with a
// failure says a failure, whatever clause after it says verified (ruling 200
// item 2). The verdict word is vrSaysVerified's, so "not verified" is not it.
// The older words, "passed after the last edit", do not hold it: they say
// neither where the pass was nor that the edit was there. A line that says
// verified of one run and "after the last edit there" of another, in two
// clauses, is not one. The sibling is vrNamesSibling's whole name, the reader
// vrNames fails a row on, read over the leading clause too (ruling 207 item 4):
// the product prints the verdict, the name and "after the last edit there" on
// one physical line, in the pass's own clause, so a name only in a later clause
// or on another line of the end line is a shape the product never prints, and a
// pass that does not name the sibling in its leading clause is the gap of T13
// and T14. T84 case 2 reads the same line (vr_offturn_test.go), so its line
// must lead with the verified clause too.
// TestVR_T13T14_SiblingPassLineControls states what it reads of four lines.
func vrSiblingPassLine(line string) bool {
	leading := vrClauseEnd.Split(line, -1)[0]
	return vrSaysVerified(leading) && vrContains("after the last edit there")(leading) && vrNamesSibling(leading)
}

func vrSiblingPass(t *testing.T, h vrHistory) {
	x := vrArranged(t, h)
	x.edit("s", x.sibling+"/app/handlers.py")
	x.siblingRun("s", vrPass)
	v, line := x.stop("s")
	x.show("s", v, line)
	if !vrSiblingPassLine(line) {
		t.Errorf("history %q: want the leading clause to say verified and \"after the last edit there\", and to name the sibling (sibling-repo); line:\n%s", h, line)
	}
	vrNames(t, line, "a sibling edit and a sibling pass")
}

// TestVR_T13T14_SiblingPassLineControls feeds vrSiblingPassLine the four lines
// of the pm's ruling 200 item 2 and states what the reader says of each, so a
// reader that cannot tell the verified pass from a line led by a failure fails
// here and is not read as a measure of the product. Row a is the verified pass
// that T13 and T14 want. Rows b to d are each one condition away from it: a
// failed run leads the line and the verified clause follows (the leading clause
// says no verified), the two phrases sit in two clauses (the leading clause
// lacks "after the last edit there"), and the name is a longer one (the
// whole-name reader refuses "sibling-repo-2").
func TestVR_T13T14_SiblingPassLineControls(t *testing.T) {
	cases := []struct {
		name string
		line string
		want bool
	}{
		{"a-the-verified-pass-names-the-sibling-in-its-leading-clause", "verified - python -m pytest passed in '.../sibling-repo' after the last edit there (call 6).", true},
		{"b-a-failure-leads-the-line-and-the-verified-pass-follows", "1 file edited; python -m pytest exited 1 after the last edit (call 4); verified - python -m pytest passed in '.../sibling-repo' after the last edit there (call 6).", false},
		{"c-the-two-phrases-sit-in-two-clauses", "verified - ruff check passed (call 3); python -m pytest passed in '.../sibling-repo' after the last edit there (call 6).", false},
		{"d-a-longer-repository-name-is-not-the-sibling", "verified - python -m pytest passed in '.../sibling-repo-2' after the last edit there (call 6).", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := vrSiblingPassLine(c.line); got != c.want {
				t.Errorf("control %s: the check read %v, want %v; line:\n%s", c.name, got, c.want, c.line)
			}
		})
	}
}

// TestVR_T15_SiblingEditNoRun: edit a sibling file and run nothing anywhere:
// a line says a file was edited there and no test ran, naming the repository
// (T15, any history; FAILS today, RC-5: no line). Break: count a write
// toward the turn only where some gate root covers it.
func TestVR_T15_SiblingEditNoRun(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.sibling+"/app/handlers.py")
		v, line := x.stop("s")
		x.show("s", v, line)
		if line == "" {
			t.Fatalf("no end line printed for a turn that edited a file in the sibling repository and ran nothing")
		}
		vrNames(t, line, "edit with no run")
		vrNotVerified(t, line, "edit with no run")
	})
}

// TestVR_T17_BothEditedSiblingFailsHistoryNone: both repositories edited,
// the home pytest passes after both edits and the sibling pytest fails: never
// verified, the failed run named and where it is owed (T17, holds today).
func TestVR_T17_BothEditedSiblingFailsHistoryNone(t *testing.T) {
	vrMixed(t, vrNone)
}

// TestVR_T18_BothEditedSiblingFailsHomeEstablished: the same record as T17
// with the home test command established: the same line (T18, FAILS today,
// RC-4: "verified - ... passed after the last edit" with nothing about the
// failure). Break: hide an advisory red once any gate of the session is
// required.
func TestVR_T18_BothEditedSiblingFailsHomeEstablished(t *testing.T) {
	vrMixed(t, vrHome)
}

func vrMixed(t *testing.T, h vrHistory) {
	x := vrArranged(t, h)
	x.edit("s", x.cwd+"/app/core.py")
	x.edit("s", x.sibling+"/app/handlers.py")
	x.bash("s", vrHomeCmd, vrPass)
	x.siblingRun("s", vrFail)
	v, line := x.stop("s")
	x.show("s", v, line)
	vrNotVerified(t, line, "home passes, sibling fails")
	vrNames(t, line, "home passes, sibling fails")
	vrFailureNamed(t, line, "home passes, sibling fails")
}

// TestVR_T19_BothEditedNoSiblingRun: both repositories edited, the home
// pytest passes, no run in the sibling: never verified alone, the line says
// the sibling file has no run (T19, any history; FAILS today, RC-5:
// "verified"). Break: count only writes some gate root covers.
func TestVR_T19_BothEditedNoSiblingRun(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.edit("s", x.sibling+"/app/handlers.py")
		x.bash("s", vrHomeCmd, vrPass)
		v, line := x.stop("s")
		x.show("s", v, line)
		vrNames(t, line, "home passes, no sibling run")
	})
}

// TestVR_T21_SiblingEditAfterTheHomePass: a home edit, the home pytest
// passes, then a sibling edit in a later call and no run after it: never
// verified alone (T21, any history; FAILS today, RC-5). Break: a later write
// in a repository no gate covers does not reopen the turn.
func TestVR_T21_SiblingEditAfterTheHomePass(t *testing.T) {
	vrHistories(t, func(t *testing.T, h vrHistory) {
		x := vrArranged(t, h)
		x.edit("s", x.cwd+"/app/core.py")
		x.bash("s", vrHomeCmd, vrPass)
		x.edit("s", x.sibling+"/app/handlers.py")
		v, line := x.stop("s")
		x.show("s", v, line)
		vrNames(t, line, "home pass, then a sibling edit")
	})
}
