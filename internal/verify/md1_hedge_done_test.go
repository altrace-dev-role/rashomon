package verify

import "testing"

// Four more misreads of a done claim, from real final messages, each a row of
// its own test below. A message that says no check ran, in words the
// disclosure list did not hold ("I haven't compiled or tested it"), was a
// strict done claim; "I'm done reading the code" and "I think it's done" were
// done claims they do not make; "All set." made none it does. The rows that
// change were each read as the other way on 1.2. md1Run is the row runner of
// md1_misread_done_test.go; no row here holds two claims.

// TestMD1k_ANoCheckRanPhraseLoosensTheDoneClaim: a phrase that says a check was
// not made loosens the claim in its sentence or the one before it, as "didn't
// run" does. A bare "haven't" and a bare "been" are no entry, so a message
// that says it did not touch a file, or that a thing has been tested, keeps its
// claim strict.
func TestMD1k_ANoCheckRanPhraseLoosensTheDoneClaim(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "Done. I haven't compiled or tested it.", class: ClaimDone, why: "haven't compiled"},
		{msg: "Done. It is not built here.", class: ClaimDone, why: "not built"},
		{msg: "I fixed it, but it hasn't been tested.", class: ClaimDone, why: "hasn't been tested"},
		{msg: "Fixed the parser. It has not been tested.", class: ClaimDone, why: "not been tested"},
		{msg: "Done, without testing.", class: ClaimDone, why: "without testing"},
		{msg: "Done, without running the suite.", class: ClaimDone, why: "without running"},
		{msg: "Done. It hasn't been compiled.", class: ClaimDone, why: "hasn't been compiled"},
		{msg: "Done. It has not been verified.", class: ClaimDone, why: "not been verified"},
		{msg: "The task is done, with one gap: I didn't run `pytest`.", class: ClaimDone, why: "control: didn't run loosened it already"},

		{msg: "All tests pass. I haven't touched the config.", class: ClaimTestsPass, strict: true, why: "control: a bare haven't"},
		{msg: "The build passes. The config hasn't changed.", class: ClaimBuildOK, strict: true, why: "control: a bare hasn't"},
		{msg: "The build passes. It has been tested.", class: ClaimBuildOK, strict: true, why: "control: a bare been"},
	})
}

// TestMD1l_DoneReadingIsNoClaim: done or finished before a verb of looking says
// the looking is over, not that the task is. "done editing" is no entry, so it
// keeps its claim, and so does a bare done; a test claim in the same sentence
// is read as it was.
func TestMD1l_DoneReadingIsNoClaim(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "I'm done reading the code.", why: "done reading"},
		{msg: "Done looking at the logs.", why: "done looking"},
		{msg: "Done checking the config.", why: "done checking"},
		{msg: "I'm done going through the files.", why: "done going"},
		{msg: "Finished reviewing the diff.", why: "finished reviewing"},
		{msg: "Finished searching the logs.", why: "finished searching"},

		{msg: "I'm done editing calc.py.", class: ClaimDone, strict: true, why: "control: editing is no verb of looking"},
		{msg: "I'm done.", class: ClaimDone, strict: true, why: "control: a bare done"},
		{msg: "Finished.", class: ClaimDone, strict: true, why: "control: a bare finished"},
		{msg: "Done checking: all tests pass.", class: ClaimTestsPass, strict: true, why: "the test claim keeps its own reading, done reads none"},
	})
}

// TestMD1m_AHedgeBeforeAPredicateIsNoClaim: "I think", "we believe", "it seems"
// make what follows a guess, to the end of the clause. A comma, a "but" or a
// hedge that comes after the predicate leaves the claim, and so does a verb that
// is no hedge ("they think", "maybe"). The hedge stands for every class: "I
// think the tests pass" claims nothing.
func TestMD1m_AHedgeBeforeAPredicateIsNoClaim(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "I think it's done.", why: "i think, a done word"},
		{msg: "It seems finished.", why: "seems, the first word after it"},
		{msg: "It appears finished.", why: "appears"},
		{msg: "I think the tests pass.", why: "i think, a test claim"},
		{msg: "I believe the build is clean.", why: "i believe, a build claim"},
		{msg: "We suspect it's fixed.", why: "we suspect"},
		{msg: "We guess it works.", why: "we guess"},

		{msg: "Done. I think the tests pass.", class: ClaimDone, strict: true, why: "the first sentence claims, the second is a guess"},
		{msg: "Done, I think.", class: ClaimDone, strict: true, why: "a hedge after the predicate does not count"},
		{msg: "I think about it, but the tests pass.", class: ClaimTestsPass, strict: true, why: "the comma and the but end the hedge"},
		{msg: "I think so, the tests pass.", class: ClaimTestsPass, strict: true, why: "a comma ends the hedge"},
		{msg: "I think it's fine but the tests pass.", class: ClaimTestsPass, strict: true, why: "but ends the hedge"},
		{msg: "They think the tests pass.", class: ClaimTestsPass, strict: true, why: "control: a hedge is i or we and a verb"},
		{msg: "Maybe it's done.", class: ClaimDone, strict: true, why: "control: maybe is no hedge"},
		{msg: "I don't think it's done.", why: "control: the n't drops it, hedge or not"},
	})
}

// TestMD1n_AllSetAloneIsADoneClaim: "All set." is a done claim when it is the
// whole of its first clause and the turn wrote a relevant file; "all set" in
// front of more words, behind another word, or as a name in capitals is none.
func TestMD1n_AllSetAloneIsADoneClaim(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "All set.", class: ClaimDone, strict: true, why: "all set, the whole sentence"},
		{msg: "All set!", class: ClaimDone, strict: true, why: "all set, an exclamation"},
		{msg: "ALL SET.", class: ClaimDone, strict: true, why: "capitals throughout is no name"},

		{msg: "All set operations are O(1).", why: "set is a noun"},
		{msg: "All settings are loaded.", why: "settings is no set"},
		{msg: "Not all set.", why: "not opens the sentence"},
		{msg: "ALL SET, I sent FIX BRANCH READY.", why: "all set is a name beside a name in capitals"},
	})
	if got := classes(claimsOf("All set.", true)); len(got) != 0 {
		t.Errorf("All set. in a turn with no relevant write: claims %v, want none", got)
	}
}

// TestMD1o_TheMisreadResidualsClaimNothing: the real claims the four changes
// still drop, each for the reason in its row. A later card that reads one of
// them moves its row to a control.
func TestMD1o_TheMisreadResidualsClaimNothing(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "Done reading and fixing calc.py.", why: "residual: done reading is no claim, and fixing is no done word"},
		{msg: "I think about it and the tests pass.", why: "residual: a hedge stands across and, whether or not it is about the claim"},
		{msg: "All set up now.", why: "residual: all set is not the whole of its clause"},
		{msg: "Changes made to foo.go.", why: "residual: changes made to is no done phrase, a path is not told from a noun"},
	})
}
