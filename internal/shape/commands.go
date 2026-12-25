package shape

import (
	"encoding/json"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
)

// Command is one simple command of a line as Commands reads it: its words
// from the program on, quotes removed, without assignments before the
// program, redirections with their words, or fd prefixes. Expands marks,
// word by word, a word the shell expands before running it -- a parameter, a
// command substitution, a backtick, an unquoted glob or brace -- whose text
// is not the word the program receives. Heredoc is a here-document or
// here-string feeding the command, whose text is the command's input, not
// its words. Hidden marks a command whose status is not the line's own
// (lastHiding): the line may exit 0 where the command did not, whatever
// program it runs. Guarded marks a command a `||` before it may have skipped
// (guardWalk): the line may exit 0 and the command not have run at all. No
// record holds either.
type Command struct {
	Words   []string
	Expands []bool
	Heredoc bool
	Hidden  bool
	Guarded bool
}

// Commands is every simple command of line in line order, split where the
// shell splits a list -- ;, &&, ||, |, & and an unquoted newline -- with the
// shell's reserved words before a program passed over and a stage holding
// nothing else giving no command. It reads the line once, with
// tokenizeList's reading, here-document bodies skipped, and names each
// program as the program search does (programToken). ok is false, with the
// commands read before it, where that reading stops: a control byte, a
// reading the tokenizer cannot vouch for, a program it cannot name or a
// program word the shell expands.
func Commands(line string) ([]Command, bool) {
	return commands(&listReading{cmd: line}, false)
}

// commands is Commands over line's reading, which the walks of one call
// share (listReading); pastAssignments reads on past a stage of
// assignments alone (`d=~/e;`), which names no program and so runs none,
// where Commands stops at it as a program it cannot name. The launch rule
// reads past them (launchesIn): R67's slot lines set a directory first.
func commands(line *listReading, pastAssignments bool) ([]Command, bool) {
	if controlByte(line.cmd) {
		return nil, false
	}
	toks, err := line.tokens()
	if err != nil {
		return nil, false
	}
	var out []Command
	hiding, guards := lastHiding(toks), guardWalk{toks: toks}
	ok := eachCommand(toks, pastAssignments, func(c Command, stage int) bool {
		c.Hidden, c.Guarded = stage <= hiding, guards.at(stage)
		out = append(out, c)
		return false
	})
	return out, ok
}

// lastHiding is the index of the last token of toks past which the line's
// status is no earlier stage's, -1 where there is none: a `|` or `||` (the
// status is a later stage's, or the fallback's), a `&` (the stage ran in the
// background), and a `;` or an unquoted newline with more of the line after
// it (the status is the later command's). A stage that starts at or before
// it has its status hidden (Command.Hidden). `&&` hides nothing: the line
// exits 0 past it only where the stage before it did. A newline is counted
// at the token before it, so the stage after it is not hidden by it. One
// pass over the stages, by stageEnd, and nothing kept.
func lastHiding(toks []token) int {
	last := -1
	for s := 0; s < len(toks); {
		e, next := stageEnd(toks, s)
		switch {
		case e == len(toks):
		case e == next:
			last = e - 1
		case toks[e].text == "&&", toks[e].text == ";" && next == len(toks):
		default:
			last = e
		}
		s = next
	}
	return last
}

// eachCommand is commands' reading of toks: f is called with each simple
// command in line order and the index its stage starts at, and the reading
// ends where f returns true. ok is false where the reading stops before
// that, at a stage commands stops at.
func eachCommand(toks []token, pastAssignments bool, f func(c Command, stage int) (done bool)) (ok bool) {
	for s := 0; s < len(toks); {
		e, next := stageEnd(toks, s)
		b := s
		for b < e && !toks[b].meta && toks[b].quotedAt < 0 && reservedWord(toks[b].text) {
			b++
		}
		if b < e && hasWord(toks[b:e]) {
			p, ok := programToken(toks[b:e], false)
			if !ok && pastAssignments && assignmentsOnly(toks[b:e]) {
				s = next
				continue
			}
			if !ok {
				return false
			}
			var c Command
			if expands(toks[b+p]) {
				// A program word the shell expands ends the reading, but a
				// bare [ or [[ is no expansion: it is the test builtin.
				if c, next, ok = bracketTest(toks, b+p, e, next); !ok {
					return false
				}
			} else {
				c = commandOf(toks, b+p, e)
			}
			if f(c, s) {
				return true
			}
		}
		s = next
	}
	return true
}

// assignmentsOnly reports a stage of shell assignments and nothing else: an
// operator, a redirect or an array's `(` is no assignment, and neither is a
// word the tokenizer cannot vouch for.
func assignmentsOnly(toks []token) bool {
	for _, t := range toks {
		if t.opaque || !isShellAssignment(t) {
			return false
		}
	}
	return len(toks) > 0
}

// commandOf is the command whose program is toks[p], its stage ending at e.
func commandOf(toks []token, p, e int) Command {
	c, _ := commandAndLast(toks, p, e)
	return c
}

// commandAndLast is commandOf, with the index of the token of the command's
// last word, -1 where it has none: a redirection's word is not one.
func commandAndLast(toks []token, p, e int) (c Command, last int) {
	last = -1
	for j := p; j < e; j++ {
		t := toks[j]
		switch {
		case t.meta && isRedirect(t.text):
			if t.text == "<<" {
				c.Heredoc = true
			}
			j = operatorEnd(toks, j)
			if j+1 < e && !toks[j+1].meta {
				j++
			}
		case t.meta, fdPrefix(toks, j, e):
		default:
			c.Words = append(c.Words, t.text)
			c.Expands = append(c.Expands, expands(t))
			last = j
		}
	}
	return c, last
}

// bracketTest reads the command that a bare [ or [[ at toks[p] starts, p the
// program the walk named and e the end of its stage, as the test it is: `[ X
// ]` and `[[ X ]]` read as `test X`, a command every reader of Commands
// already reads, and so a guard in front of a launch no longer ends the
// reading at the guard. The walk stopped at the bracket only because expands
// sees the `[` of its word as a glob. after is where the walk goes on: next,
// the stage's own, for a `[`; for a `[[`, the token after its `]]`, which can
// stand past e, since && and || are inside it. The test's words are kept; the
// closing `]` or `]]` and the operators inside a `[[ ]]` are dropped.
//
// ok is false, and the walk stops as it did before, at what this does not
// read: a bracket in quotes, a `[` whose stage does not end in a bare `]` of
// its own (`[x`, `a[bc]`, `[ -d x`), a `[[` with no `]]`, a newline inside
// `[[ ]]`, an operator there that a test has no use for (`;`, `|`, `&`, a
// here-document), a word there the tokenizer cannot vouch for (an expansion it
// splits might hold the `]]`), and anything after the `]]` but a separator, a
// `)` or the line's end.
func bracketTest(toks []token, p, e, next int) (c Command, after int, ok bool) {
	switch {
	case bareWord(toks[p], "["):
		read, last := commandAndLast(toks, p, e)
		if last <= p || !bareWord(toks[last], "]") {
			return Command{}, 0, false
		}
		n := len(read.Words) - 1
		c.Words = append([]string{"test"}, read.Words[1:n]...)
		c.Expands = append([]bool{false}, read.Expands[1:n]...)
		return c, next, true
	case bareWord(toks[p], "[["):
		c.Words, c.Expands = []string{"test"}, []bool{false}
		for j := p + 1; j < len(toks); j++ {
			u := toks[j]
			switch {
			case u.nlBefore || u.opaque || u.ticks > 0:
				return Command{}, 0, false
			case u.meta:
				if !doubleBracketOperator[u.text] {
					return Command{}, 0, false
				}
			case bareWord(u, "]]"):
				if k := j + 1; k < len(toks) && !toks[k].nlBefore && !(toks[k].meta && (toks[k].text == ")" || stageSeparator(toks, k))) {
					return Command{}, 0, false
				}
				return c, j + 1, true
			default:
				c.Words = append(c.Words, u.text)
				c.Expands = append(c.Expands, expands(u))
			}
		}
	}
	return Command{}, 0, false
}

// doubleBracketOperator are the operators the tokenizer splits off that a
// `[[ ]]` holds: the and and or between its tests, its grouping parens, and
// the string comparisons < and >, which are no redirections there.
var doubleBracketOperator = map[string]bool{"&&": true, "||": true, "(": true, ")": true, "<": true, ">": true}

// hasWord reports a stage holding a word, not only operators.
func hasWord(toks []token) bool {
	for _, t := range toks {
		if !t.meta {
			return true
		}
	}
	return false
}

// reservedWord reports a reserved word that may stand before a program or
// alone in a stage: it opens or closes a compound, or negates a pipeline.
func reservedWord(s string) bool {
	switch s {
	case "!", "if", "then", "else", "elif", "fi", "while", "until", "do", "done", "}", "esac":
		return true
	}
	return false
}

// expands reports a word the shell rewrites before the program sees it: an
// expansion the tokenizer does not parse, a backtick, a `$` anywhere (a
// single-quoted one too, which only costs a decision), or a glob or brace
// byte before the word's first quoted byte.
func expands(t token) bool {
	if t.opaque || t.ticks > 0 || strings.ContainsAny(t.text, "$`") {
		return true
	}
	bare := t.text
	if t.quotedAt >= 0 && t.quotedAt <= len(bare) {
		bare = bare[:t.quotedAt]
	}
	return strings.ContainsAny(bare, "*?[{")
}

// CommandLine is the command line a shell tool's input carries, the one
// Derive reads, decoded for a caller that matches it against a rule in
// memory: false for any other tool, for an input with no string command,
// and for a command whose encoded form is over max bytes, refused before it
// is decoded so a large line costs no copy. It is one of the four places a
// substring of a tool input leaves this package (see the package comment),
// and no record stores what it returns.
func CommandLine(toolName string, toolInput json.RawMessage, max int) (string, bool) {
	if verbForTool(toolName) != VerbExecute {
		return "", false
	}
	s, ok := inputField(toolInput, "command")
	if !ok || s.Kind != jsonscan.String || int(s.Len)-2 > max {
		return "", false
	}
	// The encoded length bounds the read only roughly: decoding can grow the
	// text, an invalid byte becoming U+FFFD's three, so the cap is held again
	// on what was decoded.
	line, ok := stringValue(toolInput, s)
	if !ok || len(line) > max {
		return "", false
	}
	return line, true
}
