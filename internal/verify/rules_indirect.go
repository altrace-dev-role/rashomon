package verify

import (
	"path"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
)

// The readings of commandMatch (rules.go) that are never a match: a command
// that may run the rule's program where its words do not show it at the
// argv's places. Each answers undecided or no.

// optionBefore is a command of the rule's program whose word k is not the
// argv's: undecided where that word is an option and the argv's remaining
// words follow it in order, each as itself or as an expanding word, and the
// rule's condition may hold over the words from the option on; else no. An
// option may take the next word as its value or not, which only the
// program's own grammar tells, so the words are not aligned and nothing here
// is a match.
func optionBefore(m *spec.CommandMatch, c shape.Command, k int) tri {
	if !strings.HasPrefix(c.Words[k], "-") {
		return triNo
	}
	a := k
	for j := k + 1; j < len(c.Words) && a < len(m.Argv); j++ {
		if c.Expands[j] || c.Words[j] == m.Argv[a] {
			a++
		}
	}
	if a < len(m.Argv) {
		return triNo
	}
	return min(triMaybe, conditions(m, c.Words[k:], c.Expands[k:]))
}

// hiddenRun is whether a command whose program is not the rule's may run
// it where the line does not show it: a shell given a -c string or a
// here-document, eval, or a wrapper, with the rule's program or an expanding
// word after it.
func hiddenRun(prog, want string, c shape.Command) tri {
	sh := isShell(prog)
	switch {
	case sh && c.Heredoc:
		return triMaybe
	case sh && dashC(c.Words[1:]), prog == "eval", isWrapper(prog):
	default:
		return triNo
	}
	for j := 1; j < len(c.Words); j++ {
		if c.Expands[j] || mentions(c.Words[j], want) {
			return triMaybe
		}
	}
	return triNo
}

func isShell(p string) bool {
	switch p {
	case "sh", "bash", "zsh", "dash", "ksh", "mksh", "ash", "fish":
		return true
	}
	return false
}

// isWrapper reports a program that runs the command its words name: the
// privilege, environment and scheduling prefixes, and the ones that run it
// again, detached, under a lock, in a recorded terminal or as an applet.
func isWrapper(p string) bool {
	switch p {
	case "sudo", "doas", "env", "nohup", "time", "nice", "exec", "command", "xargs", "timeout", "stdbuf",
		"watch", "setsid", "flock", "script", "busybox":
		return true
	}
	return false
}

// dashC reports a short-option word holding c: -c, -lc, -ec.
func dashC(words []string) bool {
	for _, w := range words {
		if len(w) > 1 && w[0] == '-' && w[1] != '-' && strings.IndexByte(w, 'c') > 0 {
			return true
		}
	}
	return false
}

// mentions reports a program name in w whose base name is want: w split at
// every byte a program name cannot hold, so `cd x&&git push` names git.
func mentions(w, want string) bool {
	from := -1
	for i := 0; i <= len(w); i++ {
		if i < len(w) && nameByte(w[i]) {
			if from < 0 {
				from = i
			}
			continue
		}
		if from >= 0 && path.Base(w[from:i]) == want {
			return true
		}
		from = -1
	}
	return false
}

func nameByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("._+-/", c) >= 0
}
