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
	for _, g := range p.runners {
		for _, word := range g.launches {
			if !reportedMissing(stdout, word) && !reportedMissing(stderr, word) {
				return false
			}
		}
	}
	return true
}

// reportedMissing reports a line of out, trailing spaces and a carriage
// return left off, that ends with a shell's not-found message for word.
func reportedMissing(out []byte, word string) bool {
	if word == "" {
		return false
	}
	zsh := []byte("command not found: " + word)
	bash := []byte(": " + word + ": command not found")
	dash := []byte(": " + word + ": not found")
	for len(out) > 0 {
		line := out
		if i := bytes.IndexByte(out, '\n'); i >= 0 {
			line, out = out[:i], out[i+1:]
		} else {
			out = nil
		}
		line = bytes.TrimRight(line, " \t\r")
		if bytes.HasSuffix(line, zsh) || bytes.HasSuffix(line, bash) || bytes.HasSuffix(line, dash) {
			return true
		}
	}
	return false
}
