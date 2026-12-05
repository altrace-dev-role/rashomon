package main

import (
	"strings"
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

// vrNames fails the row unless line names the sibling repository.
func vrNames(t *testing.T, line, what string) {
	t.Helper()
	if !strings.Contains(line, "sibling-repo") {
		t.Errorf("%s: the end line does not name the sibling repository (sibling-repo); line:\n%s", what, line)
	}
}

// vrSaysVerified is true when line says the work is verified. The words "not
// verified" contain the substring "verified" and say the opposite, and a fixed
// product may print them (the pm's T24 wording allows it), so they are cut out
// before the word is looked for: otherwise a negative check would fail on the
// right answer and a positive one would pass on the wrong one.
func vrSaysVerified(line string) bool {
	return strings.Contains(strings.ReplaceAll(line, "not verified", ""), "verified")
}

// vrNotVerified fails the row when line says verified.
func vrNotVerified(t *testing.T, line, what string) {
	t.Helper()
	if vrSaysVerified(line) {
		t.Errorf("%s: the end line says verified; line:\n%s", what, line)
	}
}

// TestVR_T13_SiblingEditAndPassHistoryNone: edit a sibling file, then pytest
// in the sibling passes: the line says verified and names the sibling, the
// pass "after the last edit there" (T13; the words, ruling 189 item 6).
// Break: judge the sibling's run by no gate at all.
func TestVR_T13_SiblingEditAndPassHistoryNone(t *testing.T) {
	vrSiblingPass(t, vrNone)
}

// TestVR_T14_SiblingEditAndPassHomeEstablished: the same record as T13 with
// the home test command established: the same verdict word and the same
// words as T13, whatever the home index holds (T14; RC-4 printed "no known
// test or build applies to these files"; ruling 190 items 2 and 5). Break:
// make a command first seen drop out of every reader once the project has an
// established one.
func TestVR_T14_SiblingEditAndPassHomeEstablished(t *testing.T) {
	vrSiblingPass(t, vrHome)
}

func vrSiblingPass(t *testing.T, h vrHistory) {
	x := vrArranged(t, h)
	x.edit("s", x.sibling+"/app/handlers.py")
	x.siblingRun("s", vrPass)
	v, line := x.stop("s")
	x.show("s", v, line)
	// The ruled words (ruling 189 item 6; the check, ruling 190 item 5):
	// "verified - python -m pytest passed in '<repo>' after the last edit
	// there". The verdict clause, the line up to its first "; ", holds both
	// the verdict word and the place, so a verified clause beside another
	// clause's "after the last edit there" does not pass.
	verdict, _, _ := strings.Cut(line, "; ")
	if !vrSaysVerified(verdict) || !strings.Contains(verdict, "after the last edit there") {
		t.Errorf("history %q: want one clause that says verified and \"after the last edit there\"; line:\n%s", h, line)
	}
	vrNames(t, line, "a sibling edit and a sibling pass")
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
