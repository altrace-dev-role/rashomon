package shape

import (
	"bytes"
	"encoding/json"
)

// NotRun reports a line whose runners never started: the line names at least
// one runner, and the output reports the program word of every command on it
// that runs one as not found by the shell -- zsh's `command not found: WORD`
// (`(eval):1: command not found: python`), bash's `WORD: command not found`,
// dash's `WORD: not found`. `python -m pytest -q | tail -5` with no python on
// the PATH ends 0, tail's status, and printed only that line: no test ran, so
// the call is no run of pytest, and is kept as a call that names no runner.
//
// Every one, so that a fallback is not read as missing when only its first
// half was: `(uv run pytest X || python3 -m pytest X) | tail` with no uv
// says uv was not found, and python3 may have run the tests behind the pipe.
// The post hook asks it only of a success event whose status the line hid
// and whose output gave no summary: a test that prints the words itself, and
// a summary, ran. The output is read in memory and dropped, as
// PrintedStatus reads it.
func NotRun(toolName string, toolInput json.RawMessage, stdout, stderr []byte) bool {
	if verbForTool(toolName) != VerbExecute {
		return false
	}
	cmd, isShell := commandField(toolInput)
	if !isShell {
		return false
	}
	p, _, _, _, ok := maskedRun(&listReading{cmd: cmd}, nil)
	if !ok || len(p.runners) == 0 {
		return false
	}
	missing := missingWords{}
	for _, g := range p.runners {
		for _, word := range g.launches {
			if word == "" {
				return false
			}
			missing[word] = true
		}
	}
	return missing.reportedBy(stdout, stderr)
}

// missingWords are the distinct program words no output has yet reported as
// not found.
type missingWords map[string]bool

// reportedBy reports whether every word of m ends a line of one of outs in a
// shell's not-found message for it, the line's trailing spaces and carriage
// return left off. Each output is read once, whatever the number of words:
// a line names the word it reports (strike), so it is looked up in m, where a
// search of the output for each word cost the two multiplied.
func (m missingWords) reportedBy(outs ...[]byte) bool {
	for _, out := range outs {
		for len(out) > 0 && len(m) > 0 {
			line := out
			if i := bytes.IndexByte(out, '\n'); i >= 0 {
				line, out = out[:i], out[i+1:]
			} else {
				out = nil
			}
			line = bytes.TrimRight(line, " \t\r")
			if rest, ok := bytes.CutSuffix(line, []byte(": command not found")); ok {
				m.strike(rest, "")
			}
			if rest, ok := bytes.CutSuffix(line, []byte(": not found")); ok {
				m.strike(rest, "")
			}
			m.strike(line, "command not found")
		}
	}
	return len(m) == 0
}

// strike takes from m the word that ends text right after its last ": ", with
// before in front of that. No word holds a ": " of its own: a program word has
// no blank in it (plainWord).
func (m missingWords) strike(text []byte, before string) {
	at := bytes.LastIndex(text, []byte(": "))
	if at >= 0 && bytes.HasSuffix(text[:at], []byte(before)) {
		delete(m, string(text[at+2:]))
	}
}
