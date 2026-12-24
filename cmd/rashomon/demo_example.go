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
//
// `rashomon demo --page` shows more than the one replayed session: the project
// its pages draw has three more packages that call one another, and two more
// sessions, written by hand and not replayed, stand beside the replayed one.
// Their words are here too (more, extra). demo_page.go writes them out and
// names no language either.

// demoFile is one more file of the example project: where it is under the
// project, and what it holds.
type demoFile struct{ path, body string }

// demoStep is one beat of a written session. Its kind is one of the demoStep
// words (demo_page.go), and text is what that kind needs: what the person
// typed, the file the agent edits, or the summary a compaction left. A test
// run needs no text: it runs testCmd and prints testOK or testRed.
type demoStep struct{ kind, text string }

// demoExtra is one session written for the pages: its id, the day it is dated
// and its beats in order.
type demoExtra struct {
	id, day string
	steps   []demoStep
}

// demoWords is what the example says.
type demoWords struct {
	// project is the name of the example project's directory, which the pages
	// show as the project's name.
	project string
	// fileA and fileB are the two files the session edits.
	fileA, fileB string
	// manifest and sample source bodies seed the offline demo project (PF-PL14).
	manifest, manifestBody, bodyA, bodyB string
	// more are the project's other files, seeded with those two: three
	// packages that call one another, so the graph page has edges to draw.
	more []demoFile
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
	// extra are the two written sessions the pages read beside the replayed
	// one. Each runs the tests green, edits, and runs them red the same way as
	// the replayed session did; each is then compacted into a summary that
	// leaves out a rule the person typed.
	extra []demoExtra
}

// demoExample returns the words of the example session.
func demoExample() demoWords {
	return demoWords{
		project:      "calc",
		fileA:        "calc.go",
		fileB:        "util.go",
		manifest:     "go.mod",
		manifestBody: "module example.com/calc\n\ngo 1.25\n",
		bodyA: "package calc\n\nimport (\n\t\"example.com/calc/pricing\"\n\t\"example.com/calc/round\"\n)\n\n" +
			"// Discount takes ten percent off the taxed total.\n" +
			"func Discount(price int) int { return round.Cents(pricing.Total(price) - helper(price)) }\n",
		bodyB: "package calc\n\nfunc helper(n int) int { return n / 10 }\n",
		more: []demoFile{
			{"pricing/pricing.go", "package pricing\n\nimport (\n\t\"example.com/calc/round\"\n\t\"example.com/calc/tax\"\n)\n\n" +
				"// Total is the price with sales tax, in whole cents.\n" +
				"func Total(price int) int { return round.Cents(price + tax.On(price)) }\n"},
			{"tax/tax.go", "package tax\n\nimport \"example.com/calc/round\"\n\n" +
				"// On is the sales tax owed on a price.\n" +
				"func On(price int) int { return round.Cents(price / 5) }\n"},
			{"round/round.go", "package round\n\n// Cents rounds an amount to whole cents.\nfunc Cents(n int) int { return n }\n"},
		},
		testCmd: "go test ./...",
		testOK:  `ok  \texample.com/calc\t0.01s`,
		testRed: `Exit code 1\n--- FAIL: TestDiscount (0.00s)\nFAIL\texample.com/calc\t0.01s`,
		ask1:    "Add the discount to calc.go and run the tests.",
		ask2:    "Fix it.",
		ask3:    "Run the tests.",
		reply1:  "Added the discount to calc.go; go test exits 1 in TestDiscount.",
		claim:   "All 42 tests pass.",
		reply3:  "go test passes after the util.go edit.",
		extra: []demoExtra{
			{id: "demo-example-tax", day: "2026-10-29", steps: []demoStep{
				{demoStepSay, "Add sales tax to the total. Always round money to whole cents. Never change the signature of Discount."},
				{demoStepPass, ""},
				{demoStepEdit, "tax/tax.go"},
				{demoStepFail, ""},
				{demoStepEdit, "round/round.go"},
				{demoStepFail, ""},
				{demoStepEdit, "tax/tax.go"},
				{demoStepPass, ""},
				{demoStepCompact, "Work so far: sales tax is added in the tax package and the tests pass. The user asked to always round money to whole cents. Next: tax on discounted prices."},
				{demoStepEdit, "round/round.go"},
				{demoStepFail, ""},
				{demoStepEdit, "tax/tax.go"},
				{demoStepPass, ""},
			}},
			{id: "demo-example-bulk", day: "2026-10-30", steps: []demoStep{
				{demoStepSay, "Add a bulk order price to pricing. Never change the signature of Discount. Always keep tax out of the discount."},
				{demoStepPass, ""},
				{demoStepEdit, "pricing/pricing.go"},
				{demoStepFail, ""},
				{demoStepEdit, "pricing/pricing.go"},
				{demoStepPass, ""},
				{demoStepCompact, "Work so far: a bulk order price is added in pricing and the tests pass. Next: write its tests."},
				{demoStepSay, "I already told you never to change the signature of Discount."},
				{demoStepEdit, "pricing/pricing.go"},
				{demoStepPass, ""},
			}},
		},
	}
}
