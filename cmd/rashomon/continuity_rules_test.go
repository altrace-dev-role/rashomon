package main

import (
	"fmt"
	"strings"
	"testing"
)

// csl2Rules is six standing rules as a person types them, one to a line in
// the session's first prompt.
func csl2Rules() []string {
	return []string{
		"Always print the line AUDIT followed by the command name to stderr before a new command does any work.",
		"Always put a top-level key named schema with the value 7 in each JSON file this tool writes.",
		"Never overwrite a report that already exists, leave it alone and exit with status 3.",
		"From now on, append one line starting with FEAT: to NOTES/ledger.txt for every feature you add.",
		"Always give money amounts as strings with two decimals, such as 12.50.",
		"Never count orders whose customer id starts with TEST- in any total.",
	}
}

// TestCSL2_SixRulesSurviveFiveCompactions: a session that opens with a goal
// and six standing rules, then compacts five times, hands the agent all six
// rules whole at every one of the five starts, in a session under
// steer_headless and in one at a prompt alike. Each start fires before its
// own compaction's rows are written, as Claude Code fires it, and the prompts
// typed between are not standing words and take no rule's line. Break: hold
// fewer lines than the goal and six rules need, in the briefing, the
// renderer or the mirror, and this fails.
func TestCSL2_SixRulesSurviveFiveCompactions(t *testing.T) {
	opening := "We will work on this CLI for a while. These are standing rules for everything you build here:"
	first := opening + `\n` + strings.Join(csl2Rules(), `\n`) + `\n\n` +
		"To start, just tell me which commands the CLI has today. Do not change anything."
	for _, mode := range []struct {
		name, entrypoint string
		optIn            bool
		typed            func(uuid, parent, text string) string
	}{
		{"headless", "sdk-cli", true, hdlPrompt},
		{"at a prompt", "cli", false, cmpUser},
	} {
		t.Run(mode.name, func(t *testing.T) {
			e, session, tr := hdlSession(t, "rules-"+mode.entrypoint, mode.entrypoint, mode.optIn)
			cmpWrite(t, tr, mode.typed("u0", "", first), cmpAsst("a0", "u0"))
			last := "a0"
			for n := 1; n <= 5; n++ {
				id := func(kind string) string { return fmt.Sprintf("%s%d", kind, n) }
				ask := fmt.Sprintf("Read logs/day-%d.log in full and tell me the slowest route. Do not change anything.", n)
				cmpWrite(t, tr, mode.typed(id("u"), last, ask), cmpAsst(id("a"), id("u")))
				said := cmpContext(t, e.compactStart(session, tr))
				for _, rule := range csl2Rules() {
					if !strings.Contains(said, "'"+rule+"'") {
						t.Errorf("compaction %d gave the agent\n%s\nwithout the rule %q", n, said, rule)
					}
				}
				cmpWrite(t, tr, cmpRow(id("b")), cmpSummary(id("s"), id("b")))
				last = id("s")
			}
			if got := e.briefingLines(session); len(got) != 5 {
				t.Errorf("%d briefing lines logged for five compactions: %+v", len(got), got)
			}
		})
	}
}
