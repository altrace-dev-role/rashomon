package shape

import (
	"path"
	"strings"
)

// ScriptWords is the words of c that may name the script it runs, in line
// order, for a caller that then asks the disk which of them is a file: the
// program itself where it is spelled as a path (`./scripts/check.sh`), a
// python interpreter's operands where it runs a file (pythonFile), and a
// shell's first operand where it runs one (shellOperand). It reads the program
// past `timeout DURATION` and `time`, as the launch rule does (prefixIn). Any
// other program gives none: a word it is given is data (`grep x go.mod`), and
// a data file did not fail. A word the shell expands is never given.
//
// It is not kept in a shape: the words come from Commands, whose caller holds
// the line already.
func ScriptWords(c Command) []string {
	if len(c.Words) == 0 {
		return nil
	}
	at, prog, ok := prefixIn(c.word, 0, path.Base(c.Words[0]), len(c.Words))
	if !ok || at >= len(c.Words) {
		return nil
	}
	run := Command{Words: c.Words[at:], Expands: c.Expands[at:]}
	switch {
	case shells[prog]:
		i, cline, runs := shellOperand(run.Words[1:])
		if i++; cline || !runs || i >= len(run.Words) || run.Expands[i] {
			return nil
		}
		return run.Words[i : i+1]
	case pythonFile(run):
		var words []string
		for i, w := range run.Words[1:] {
			if w != "" && !strings.HasPrefix(w, "-") && !run.Expands[i+1] {
				words = append(words, w)
			}
		}
		return words
	case PythonProgram(prog):
		return nil
	case strings.Contains(run.Words[0], "/") && !run.Expands[0]:
		return run.Words[:1]
	}
	return nil
}
