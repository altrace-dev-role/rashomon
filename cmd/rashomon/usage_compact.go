package main

import (
	"fmt"
	"io"
	"slices"
)

// compactUsage is what `rashomon --help` prints: the commands a person
// starts from, one line each and one screen in all. The full usage is
// `rashomon help --all`. install.sh reads this text to learn what the binary
// it placed can do (demo, edit-marks, graph index, watch --agent), each at
// the start of its line, so those lines keep their words.
const compactUsage = `rashomon -- record what a Claude Code session asked to run, and check it

start here:
  rashomon demo                  see a false claim caught; changes nothing
  rashomon watch                 show what installing does; install after y
  rashomon watch --agent all     brief Codex, Cursor and Antigravity too
  rashomon edit-marks on         mark edits that move tests, skips or asserts

see what happened:
  rashomon report                what the last session asked to run, and what
                                 ran; --nono-audit PATH adds a sandbox's trail
  rashomon status                what is installed and what the store holds
  rashomon audit                 what you corrected your agent for
  rashomon spend                 what your sessions cost at API list prices

understand a repository, with no setup:
  rashomon xray                  sessions and code in one page
  rashomon graph view            the page that draws what uses what
  rashomon graph impact NAME     who depends on a symbol, route or table

brief the agent from its code:
  rashomon graph index           index this repository
  rashomon graph workspace       find what it shares with those beside it
  rashomon learn mine            propose lessons from repeated mistakes
  rashomon mcp                   serve the brief and impact to an agent

turn it off:
  rashomon pause                 stop recording; rashomon resume starts again
  rashomon forget --host H       erase part of the record
  rashomon detach                remove what watch installed, keep the record
  rashomon purge                 detach, then delete the record

  rashomon COMMAND --help        one command, in full
  rashomon help --all            every command and flag
`

// cmdHelp answers help, --help and -h: the short screen, or, with --all
// anywhere after it, the full usage. Whatever else follows is let be, so a
// person who asks for help is never refused it.
func cmdHelp(args []string, stdout io.Writer) {
	if slices.Contains(args, "--all") {
		usage(stdout)
		return
	}
	fmt.Fprint(stdout, compactUsage)
}
