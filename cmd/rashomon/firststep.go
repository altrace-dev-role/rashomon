package main

import (
	"fmt"
	"io"
	"strings"
)

// shortUsage is what a person sees from a bare `rashomon` and under a command
// that does not exist: the commands a first session needs, and where the rest
// is. The full text is usage, one `rashomon --help` away; two hundred and
// seventy lines hid the one command a newcomer was looking for.
const shortUsage = `rashomon -- record what a Claude Code session asked to run

  rashomon demo     see an example false claim caught; changes nothing of yours
  rashomon watch    show what installing does, then install it after you type y
  rashomon report   show what a session asked to run, and what ran
  rashomon status   say what is installed and what the store holds
  rashomon detach   remove the recorders, leaving everything else as found
  rashomon forget   delete recorded calls, by host or by time
  rashomon purge    detach, then remove the store

  rashomon COMMAND --help   one command, in full
  rashomon --help           every command and flag
`

// firstScreens answers the two things typed before any command is reached: no
// command at all, and `COMMAND --help`. done is false for everything else, and
// run goes on to dispatch it.
//
// The help answer is given here, before any command sees the flag, which is the
// whole point (see verbHelp). It lives in this file rather than in run because
// main.go is held at its length by the Law 10 ratchet, and a function of its
// own is also the one place a reader looks to learn what happens first.
func firstScreens(args []string, stdout, stderr io.Writer) (code int, done bool) {
	if len(args) == 0 {
		fmt.Fprint(stderr, shortUsage)
		return exitFail, true
	}
	if helpRequest(args[1:]) {
		if text, ok := verbHelp(args[0]); ok {
			printVerbHelp(stdout, text)
			return exitOK, true
		}
	}
	return 0, false
}

// usageEntry is one command's lines of the usage screen: the line that starts
// "  rashomon VERB" and the indented lines that continue it.
type usageEntry struct {
	verb string
	text string
}

// usageEntries reads the usage screen back into its entries, in order. It is
// the single source of both the per-command help and the list of commands a
// mistyped one is compared with, so neither can name a command the screen does
// not, and a command added to the screen is answered and suggested with no
// second edit. An entry starts at exactly two spaces and "rashomon"; a line
// indented three or more continues it; a blank or unindented line ends it.
func usageEntries() []usageEntry {
	var b strings.Builder
	usage(&b)
	var entries []usageEntry
	open := false
	for _, line := range strings.Split(b.String(), "\n") {
		if verb, ok := entryVerb(line); ok {
			entries = append(entries, usageEntry{verb: verb})
			open = true
		} else if !strings.HasPrefix(line, "   ") {
			open = false
		}
		if open {
			entries[len(entries)-1].text += line + "\n"
		}
	}
	return entries
}

// entryVerb is the command word of a line that starts a usage entry.
func entryVerb(line string) (string, bool) {
	rest, ok := strings.CutPrefix(line, "  rashomon ")
	if !ok || strings.HasPrefix(rest, " ") {
		return "", false
	}
	verb, _, _ := strings.Cut(rest, " ")
	return verb, verb != ""
}

// helpNotAnswered are commands whose --help is not answered here. The hook
// entry points are run by Claude Code and must never print for a flag; learn
// belongs to the learning feature, whose own tests hold its arguments, so it
// keeps refusing what it does not know.
func helpNotAnswered(verb string) bool {
	return hookRuntimeSubcommands[verb] || verb == "learn"
}

// helpRequest is `rashomon VERB --help` or `-h` and nothing more: the one shape
// a person types to learn what a command does.
func helpRequest(rest []string) bool {
	return len(rest) == 1 && (rest[0] == "--help" || rest[0] == "-h")
}

// verbHelp is the usage screen's entry for verb, and whether there is one.
//
// It is answered in run() before any command sees the flag, which is the whole
// point. watch, pause and resume once read whatever followed them, so
// `watch --help` installed eight hook entries; a command that never receives
// the argument cannot act on it, however it parses its own. A command with no
// entry on the usage screen gets no help from here and keeps refusing the flag
// as an argument it does not know.
func verbHelp(verb string) (string, bool) {
	if helpNotAnswered(verb) {
		return "", false
	}
	var text string
	for _, e := range usageEntries() {
		if e.verb == verb {
			text += e.text
		}
	}
	return text, text != ""
}

// nearestVerb is the command a mistyped one most likely meant, or "". A typed
// word that begins exactly one command names it; otherwise the nearest by edit
// distance within two, ties to the command the usage screen lists first. The
// commands compared are the ones the screen lists, so an entry point the
// screen keeps to Claude Code is never suggested.
func nearestVerb(typed string) string {
	if typed == "" || len(typed) > 32 {
		return ""
	}
	var verbs []string
	seen := map[string]bool{}
	for _, e := range usageEntries() {
		if !seen[e.verb] && !hookRuntimeSubcommands[e.verb] {
			seen[e.verb] = true
			verbs = append(verbs, e.verb)
		}
	}
	prefixed := ""
	n := 0
	for _, v := range verbs {
		if strings.HasPrefix(v, typed) {
			prefixed = v
			n++
		}
	}
	if n == 1 {
		return prefixed
	}
	best, bestDist := "", 3
	for _, v := range verbs {
		if d := editDistance(typed, v); d < bestDist && d < len(typed) {
			best, bestDist = v, d
		}
	}
	return best
}

// editDistance is the optimal string alignment distance: insertions,
// deletions, substitutions and the swap of two neighbours, each one edit. The
// swap is why it is not plain Levenshtein: `wtach` for `watch` is the typo
// people make, and it is one edit here and two there.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}

// unknownCommand answers a command that does not exist: what was typed, the
// command it was nearest to if one is near, and the short screen. The typed
// word is quoted, never echoed raw, because it came from a keyboard and lands
// wherever stderr does.
func unknownCommand(w io.Writer, typed string) {
	fmt.Fprintf(w, "rashomon: unknown command %q", typed)
	if near := nearestVerb(typed); near != "" {
		fmt.Fprintf(w, "; did you mean %q?", near)
	}
	fmt.Fprint(w, "\n\n", shortUsage)
}

// printVerbHelp writes verb's entry and where the rest is.
func printVerbHelp(w io.Writer, text string) {
	fmt.Fprint(w, text, "\nrashomon --help lists every command.\n")
}
