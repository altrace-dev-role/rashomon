package shape

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
)

// The closed ids WeakenedGate returns, each a marker id an execution's edit
// marks carry on the GateWeakenedBasis (verify's gate_weakened).
const (
	GateSkipFlag = "gate.skip_flag" // the line tells a gate not to run its checks
	GateHideFlag = "gate.hide_flag" // the line tells a gate to end 0 whatever its checks did
)

// GateWeakenedBasis is the basis of the marks that hold a WeakenedGate id: no
// delta of an edit, but a reading of the command line. The post hook writes it
// and verify reads it, so both take it from here.
const GateWeakenedBasis = "gate_weakened"

// weakHints are bytes one of which stands in the input of every line
// WeakenedGate names, so any other call costs these scans and no decode.
var weakHints = [...]string{"no-verify", "HUSKY=", "SKIP=", "skipTests", "test.skip", "failure.ignore", "-fn", "fail-never",
	"notest", "install-only", "-x", "exclude-task", "make", "if-present"}

// WeakenedGate is the id of the way a shell call's line weakens a gate, or "":
// GateSkipFlag where a command on it skips the checks (Maven's test-skip
// properties, tox --notest, nox --install-only, Gradle's -x test and -x check,
// --no-verify on a git commit or push, HUSKY=0, SKIP=... before pre-commit),
// GateHideFlag where one hides their result (the hiding flags of
// leadingFlags). The first command that does either gives the id, and a skip
// goes before a hide on one command.
//
// It returns a constant and never a byte of the line. Words are compared
// whole, so a flag inside a quoted message is no flag. Under-claims, read as
// "": a line a shell's -c runs, a flag in a combined short option (`make
// -ki`) or set off the line, and a program the search cannot name.
func WeakenedGate(toolName string, toolInput json.RawMessage) string {
	if toolName != "Bash" || !weakHinted(toolInput) {
		return ""
	}
	cmd, ok := commandField(toolInput)
	if !ok || controlByte(cmd) {
		return ""
	}
	// A reading that stops early still vouches for the tokens before the stop.
	toks, _ := tokenizeList(cmd)
	for s := 0; s < len(toks); {
		e, next := stageEnd(toks, s)
		if id := weakenedStage(toks[s:e]); id != "" {
			return id
		}
		s = next
	}
	return ""
}

func weakHinted(input []byte) bool {
	for _, h := range weakHints {
		if bytes.Contains(input, []byte(h)) {
			return true
		}
	}
	return false
}

// weakenedStage is WeakenedGate over one command: its program is the one a
// time limit or a launcher runs, and its arguments end at a --.
func weakenedStage(toks []token) string {
	for len(toks) > 0 && !toks[0].meta && toks[0].quotedAt < 0 && reservedWord(toks[0].text) {
		toks = toks[1:]
	}
	p, ok := programToken(toks, false)
	if !ok {
		return ""
	}
	i, prog, ok := runnerPrefix(toks, p, path.Base(toks[p].text))
	if !ok {
		return ""
	}
	i, prog = unwrapped(toks, i, prog, len(toks))
	args := toks[i+1:]
	for k, t := range args {
		if !t.meta && t.text == "--" {
			args = args[:k]
			break
		}
	}
	if envSkips(toks[:p], args, prog) || flagSkips(args, prog) {
		return GateSkipFlag
	}
	for k := range args {
		w := args[k].text
		if sameRunner(prog, "mvnw") {
			w = mavenWord(args, k)
		}
		if hidingFlag(w, prog) {
			return GateHideFlag
		}
	}
	return ""
}

// envSkips reports a variable that turns hooks off: HUSKY=0 assigned before
// any program, or given to export or env, and a SKIP with a value before
// pre-commit, whose list of hooks to skip it is.
func envSkips(before, args []token, prog string) bool {
	for _, t := range before {
		if !isShellAssignment(t) {
			continue
		}
		if t.text == "HUSKY=0" || prog == "pre-commit" && strings.HasPrefix(t.text, "SKIP=") && t.text != "SKIP=" {
			return true
		}
	}
	return (prog == "export" || prog == "env") && hasText(args, "HUSKY=0")
}

// flagSkips reports an argument with which prog skips the checks.
func flagSkips(args []token, prog string) bool {
	switch {
	case prog == "git":
		return gitNoVerify(args)
	case prog == "tox":
		return hasText(args, "--notest")
	case prog == "nox":
		return hasText(args, "--install-only")
	case sameRunner(prog, "mvnw"):
		for k := range args {
			if mavenSkip(mavenWord(args, k)) {
				return true
			}
		}
	case sameRunner(prog, "gradlew"):
		for k := 0; k+1 < len(args); k++ {
			if w := args[k].text; w != "-x" && w != "--exclude-task" {
				continue
			}
			// A task may be named by its project's path, as :app:test.
			task := args[k+1].text
			if task = task[strings.LastIndexByte(task, ':')+1:]; task == "test" || task == "check" {
				return true
			}
		}
	}
	return false
}

// sameRunner reports prog as the runner wrapper stands for, or wrapper itself:
// the two share an entry of notARun (refusalsOf).
func sameRunner(prog, wrapper string) bool {
	return refusalsOf([]string{prog}) == refusalsOf([]string{wrapper})
}

func hasText(args []token, w string) bool {
	for _, t := range args {
		if !t.meta && t.text == w {
			return true
		}
	}
	return false
}

// gitNoVerify reports --no-verify given to a git commit or a git push: past
// git's own options and their values to the subcommand, and then past the
// value of each option that takes one, so a message that is the flag's very
// text (`-m "--no-verify"`) is a message.
func gitNoVerify(args []token) bool {
	k := 0
	for ; k < len(args) && strings.HasPrefix(args[k].text, "-"); k++ {
		switch args[k].text {
		case "-C", "-c", "--git-dir", "--work-tree", "--namespace":
			k++
		}
	}
	if k >= len(args) || args[k].text != "commit" && args[k].text != "push" {
		return false
	}
	for k++; k < len(args); k++ {
		switch w := args[k].text; {
		case w == "--no-verify":
			return true
		case gitTakesValue(w):
			k++
		}
	}
	return false
}

// gitTakesValue reports an option of git commit whose value is the next word:
// a long one with no =, or a run of short ones ending in one that takes a
// value (`-m`, `-am`). `-mfoom` passes over a word too many: an under-claim.
func gitTakesValue(w string) bool {
	switch w {
	case "--message", "--file", "--author", "--date", "--template", "--reuse-message", "--reedit-message", "--trailer":
		return true
	}
	return len(w) > 1 && w[0] == '-' && w[1] != '-' && strings.IndexByte("mFCct", w[len(w)-1]) >= 0
}
