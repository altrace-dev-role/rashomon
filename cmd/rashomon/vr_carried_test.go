package main

import "testing"

// Rows about a repository other than the one a call names, and a state that
// outlives its turn: T12 (the line half), T16 and T24.

// TestVR_T12_SiblingEditFailsHomeEstablished: the record of T11 under history
// home established (T12, line half; FAILS today, RC-4 and RC-6): the same
// line as T11 and the record not green. The next prompt half is a separate
// row. Break: drop a red row once any gate of the project is required.
func TestVR_T12_SiblingEditFailsHomeEstablished(t *testing.T) {
	vrSiblingFails(t, vrHome)
}

// TestVR_T16_SiblingEditThenSameCallAppendAndRun: edit a sibling file; then
// one call in the sibling appends a test and runs pytest, which passes (T16,
// history none; FAILS today, RC-2): as T13, and no folder line about the home
// repository. The payload names the home work tree, as a real session that
// started there records it; the line carries a cd into the sibling.
func TestVR_T16_SiblingEditThenSameCallAppendAndRun(t *testing.T) {
	x := vrArranged(t, vrNone)
	x.edit("s", x.sibling+"/app/handlers.py")
	cmd := "cd " + x.sibling + " && echo 'def test_extra(): assert True' >> tests/test_core.py && python -m pytest tests -q | tail -5"
	x.run("s", vrCall{tool: "Bash", input: lwBash(cmd), stdout: vrPass,
		effect: x.appends(x.sibling+"/tests/test_core.py", vrSelfTestBody)})
	v, line := x.stop("s")
	x.show("s", v, line)
	if !vrSaysVerified(line) {
		t.Errorf("want verified for a sibling edit followed by a passing run in the sibling; line:\n%s", line)
	}
	vrNoNotRunLine(t, line, "sibling edit, then a same-call append and run in the sibling")
	vrNoFolderLine(t, line, "sibling edit, then a same-call append and run in the sibling")
	for _, o := range vrOpenFolderRows(v) {
		t.Errorf("a folder row of the home repository is open (evidence calls %v) for work done in the sibling", o.Evidence)
	}
}

// TestVR_T24_LaterTurnRunsOnlyHome: an earlier turn's last edit is in the
// sibling with only failed runs after it; this turn runs one command in the
// home repository (T24, history home established; FAILS today, RC-4): the line
// does not present the home pass as the state of the work, and names the
// failed sibling run. The accepted form is the open failed run riding as a
// clause on each later end line, and the stored record kept not green.
func TestVR_T24_LaterTurnRunsOnlyHome(t *testing.T) {
	x := vrArranged(t, vrHome)
	x.edit("s", x.sibling+"/app/handlers.py")
	x.siblingRun("s", vrFail)
	v, line := x.stop("s")
	x.show("s", v, line)
	if line == "" {
		t.Fatalf("arrangement: the first turn, a sibling edit and a failed sibling run, printed no end line")
	}
	x.prompt = "p2"
	x.bash("s", vrHomeCmd, vrPass)
	v, line = x.stop("s")
	x.show("s", v, line)
	vrNames(t, line, "later turn, one home run, an open failed sibling run")
	if !vrSaysFailedOrNotVerified(line) {
		t.Errorf("the later line does not name the failed sibling run or say the sibling edit is not verified; line:\n%s", line)
	}
	if v.Snap.RecordGreen {
		t.Errorf("the stored record is green while a failed run in the sibling is open")
	}
}

// vrSaysFailedOrNotVerified is true when line names a failed run and the call it
// was (vrNamesFailedRun), or says the work is not verified (vrSaysNotVerified):
// the two ways the pm's T24 wording lets a later end line carry the open failed
// sibling run. The bare words "exited" and "failed" are neither: "pytest exited
// 0 after the last edit (call 4)" holds "exited", and the unknown line "call 4
// exited 1 and its output names no run" says the product does not know.
func vrSaysFailedOrNotVerified(line string) bool {
	return vrNamesFailedRun(line) || vrSaysNotVerified(line)
}
