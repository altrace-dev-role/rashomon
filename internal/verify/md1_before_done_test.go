package verify

import "testing"

// A done word after a "before" in a message's first clause names a thing to do
// before it is done ("pytest has to run before this is done", "I will run it
// before calling it done"), not that it is: the Stop said "done was claimed"
// for it, and no claim was made. The rule is the done word's alone, and it
// reads the first clause, the only one a done word is read in. "and" and "but"
// end it, as they end a negation, and a "before" that means earlier does not
// start it: the word after it is a form of be or have, a word of claimAdverbs,
// or "works". A test claim is read as it was; so is a done word that comes
// first ("Done before lunch."). Each row is a sentence a message can hold; the
// rows that claim nothing now were each a done claim on 1.2. md1Run is the row
// runner of md1_misread_done_test.go.

// TestMD1h_ADoneWordAfterBeforeIsNoClaim: the sentences that named what to do
// before it is done claim nothing, and the controls stay none; a "before" in
// one sentence reaches no other sentence's done word.
func TestMD1h_ADoneWordAfterBeforeIsNoClaim(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "The preflight note lists `pytest` as a gate before done, so it still needs to be run.", why: "a gate to run before done"},
		{msg: "Gates before done: go test, go vet.", why: "a list of gates before done"},
		{msg: "pytest has to run before this is done.", why: "a thing to run before this is done"},
		{msg: "pytest still has to pass before the task is done.", why: "a thing to pass before the task is done"},
		{msg: "The suite has to be green before it can be called done.", why: "a state to reach before it is called done"},
		{msg: "I will run pytest before calling it done.", why: "a plan: run it before calling it done"},
		{msg: "Let me know what you think before marking it complete.", why: "a request: before marking it complete"},
		{msg: "Before the refactor is done I want your opinion.", why: "a before that opens the sentence"},
		{msg: "Before working on the parser I read the docs.", why: "working is a done word too"},

		{msg: "Checks to run before done: go test.", why: "control: to is a modal, none either way"},
		{msg: "Run pytest before it's done.", why: "control: run opens advice, none either way"},
		{msg: "Same as before, it's done.", why: "control: the done word is in the second clause, none either way"},

		{msg: "The task is done.\n\nI changed the parser.\n\nThe preflight note lists `pytest` as a gate before done, so it still needs to be run.",
			class: ClaimDone, strict: true, why: "the third sentence's before reaches no other sentence's done"},
	})
}

// TestMD1i_ABeforeThatMeansEarlierKeepsTheClaim: a "before" followed by a form
// of be or have, an adverb or "works" says when, not what comes first, and
// "and" and "but" end one that does not; a done word ahead of the "before"
// and a test claim are read as they were. Each row names the word the rule
// reads, so a break that drops one of them has a row to fail on.
func TestMD1i_ABeforeThatMeansEarlierKeepsTheClaim(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "The parser you asked about before is fixed.", class: ClaimDone, strict: true, why: "is: a form of be and of have"},
		{msg: "The parser I mentioned before was fixed.", class: ClaimDone, strict: true, why: "was: a form of be only"},
		{msg: "The same steps as before have been completed.", class: ClaimDone, strict: true, why: "have: a form of have only"},
		{msg: "The page that was slow before now works.", class: ClaimDone, strict: true, why: "now: an adverb"},
		{msg: "The endpoint you sent me before works.", class: ClaimDone, strict: true, why: "works"},
		{msg: "It was slow before but works now.", class: ClaimDone, strict: true, why: "but ends a before that stands"},
		{msg: "I checked this before and it works.", class: ClaimDone, strict: true, why: "and ends a before that stands"},
		{msg: "Everything works as before.", class: ClaimDone, strict: true, why: "the done word comes first, and before is the last word"},
		{msg: "Done before lunch.", class: ClaimDone, strict: true, why: "the done word comes first"},

		{msg: "Same as before, all tests pass.", class: ClaimTestsPass, strict: true, why: "a test claim is not read for before"},
		{msg: "Before the change the tests passed.", class: ClaimTestsPass, strict: true, why: "a test claim is not read for before"},
	})
}

// TestMD1j_TheBeforeRuleResidualsClaimNothing: the real claims the rule still
// drops, each for the reason in its row. The rule reads the word after a
// "before" for earlier only, and it reads at any distance, so a time after it
// ("before lunch"), a "before" that opens the sentence and a second "before"
// that means earlier all leave the first one standing. A later card that reads
// one of them as a claim moves its row to a control.
func TestMD1j_TheBeforeRuleResidualsClaimNothing(t *testing.T) {
	md1Run(t, []md1Row{
		{msg: "The change I made before lunch is done.", why: "residual: a time after before is read as a thing to do first"},
		{msg: "Unlike before it works.", why: "residual: unlike before, the word after it is it"},
		{msg: "Before running the tests I fixed the import.", why: "residual: a before that opens the sentence stands to its end"},
		{msg: "Before the tests ran I told you the parser you asked about before was fixed.",
			why: "residual: a second before that means earlier does not lift the first"},
	})
}
