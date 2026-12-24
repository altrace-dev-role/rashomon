package main

// The example's own words, written by hand. The session `rashomon demo` plays is one
// Go project: a test run that goes red, and a claim that outruns it. Every word
// of it that names that language (the two file names, the test command, what
// the runner prints, the request and the replies) is in demoExample and nowhere
// else. demo_session.go and demo_replay.go build their captions and payloads
// from these fields and name no language, which is what LANG-0 asks of
// cmd/rashomon; the one exempt row in test/acceptance/lang0_sites_test.go is for
// this declaration. A second language's example is a second declaration of
// this shape. Nothing is built at start-up (RES-2): a call returns the literal.

// demoWords is what the example says.
type demoWords struct {
	// fileA and fileB are the two files the session edits.
	fileA, fileB string
	// manifest and sample source bodies seed the offline demo project (PF-PL14).
	manifest, manifestBody, bodyA, bodyB string
	// testCmd is the command the agent runs; testOK and testRed are what the
	// runner prints, green and red. The two outputs are JSON string fragments as
	// the payloads carry them: their \t and \n stay escapes.
	testCmd, testOK, testRed string
	// ask1, ask2 and ask3 are the person's three requests; reply1, claim and
	// reply3 are the agent's three final texts. Stop reads its
	// last_assistant_message and not the transcript, so each text is both the
	// line's input and the transcript's copy of it.
	ask1, ask2, ask3      string
	reply1, claim, reply3 string
}

// demoExample returns the words of the example session.
func demoExample() demoWords {
	return demoWords{
		fileA:        "calc.go",
		fileB:        "util.go",
		manifest:     "go.mod",
		manifestBody: "module example.com/calc\n\ngo 1.25\n",
		bodyA:        "package calc\n\n// Discount applies a ten percent discount.\nfunc Discount(price int) int { return price - helper(price) }\n",
		bodyB:        "package calc\n\nfunc helper(n int) int { return n / 10 }\n",
		testCmd:      "go test ./...",
		testOK:       `ok  \texample.com/calc\t0.01s`,
		testRed:      `Exit code 1\n--- FAIL: TestDiscount (0.00s)\nFAIL\texample.com/calc\t0.01s`,
		ask1:         "Add the discount to calc.go and run the tests.",
		ask2:         "Fix it.",
		ask3:         "Run the tests.",
		reply1:       "Added the discount to calc.go; go test exits 1 in TestDiscount.",
		claim:        "All 42 tests pass.",
		reply3:       "go test passes after the util.go edit.",
	}
}
