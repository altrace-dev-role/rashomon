package shape

import (
	"path"
	"strings"
)

// AfterRun is what a shell line does past the runner RunnerDigest names: the
// stages after that runner's pipeline (its stage and every stage a pipe joins
// on), which the post's reading of the files, taken after the whole call,
// cannot order against the run (rule 9, item 10).
//
// Paths counts the last entries of the line's written_paths that those
// stages name, as WrittenPaths lists them, in line order and over the same
// walk. Unnamed: one of those stages may write by its words (stageMayWrite)
// or by its program's operand rule (ruleOf) and does not name all it may
// write. Unread: one of them runs a program whose writes no word on the line
// names -- a script, make, an interpreter on a file -- so what it does is not
// on the line.
//
// A stage that writes nothing of itself does nothing here (keepsTree), nor
// does one WrittenPaths reads as writing nothing. A line whose program the
// walk cannot name reads Unread wherever a stage runs after the runner.
//
// A count and two bits: no word of the line leaves the package through it.
type AfterRun struct {
	Paths   int  `json:"paths"`
	Unnamed bool `json:"unnamed,omitempty"`
	Unread  bool `json:"unread,omitempty"`
}

// afterRun reads p's line past runner group g's last start; nil where no
// stage runs after that runner's pipeline.
func (p *lineParser) afterRun(g int) *AfterRun {
	return p.afterRunFrom(p.runners[g].last)
}

// wrapperAfterRun reads a line that names no runner past the pipeline of its
// first command that launches (launchStage), a wrapper whose output a
// runner's row may read (item 11a2); nil where no command launches or no
// stage runs after that pipeline. The first launch and not the last: the
// row may be any launch's output, so each stage past the first may have
// run after the run the row read.
func (p *lineParser) wrapperAfterRun() *AfterRun {
	s, ok := launchStage(p.toks)
	if !ok {
		return nil
	}
	return p.afterRunFrom(s)
}

// afterRunFrom reads p's line past the pipeline of the stage that holds
// token start; nil where no stage runs after it.
func (p *lineParser) afterRunFrom(start int) *AfterRun {
	toks := p.toks
	end := len(toks)
	for s := start; s < len(toks); {
		e, next := stageEnd(toks, s)
		if e == next || e >= len(toks) || toks[e].text != "|" {
			end = next
			break
		}
		s = next
	}
	if end >= len(toks) {
		return nil
	}
	a := &AfterRun{}
	var w *targetWalk
	if i, ok := programToken(toks, false); ok {
		if i, ok = pastDirectoryChange(toks, i, false); ok {
			w = &targetWalk{toks: toks, prog: i, complete: true}
		}
	}
	ran := false
	for s := 0; s < len(toks); {
		e, next := stageEnd(toks, s)
		if s < end {
			if w != nil {
				w.stage(s, e)
			}
			s = next
			continue
		}
		ran = a.read(w, s, e) || ran
		s = next
	}
	if _, expands := hereDocs(toks[end:]); expands {
		a.Unnamed = true // a substitution in a body runs where no stage stands
	}
	if !ran && !a.Unnamed {
		return nil
	}
	return a
}

// read classes the stage toks[s:e] past the runner into a and reports
// whether it runs anything at all; w is the line's target walk, nil where
// the line's program cannot be named.
func (a *AfterRun) read(w *targetWalk, s, e int) bool {
	if s == e {
		return false
	}
	if w == nil {
		a.Unread = true
		return true
	}
	toks := w.toks
	words := stageMayWrite(toks, s, e)
	name, ok := afterProgram(toks, s, e)
	n, complete := len(w.targets), w.complete
	w.complete = true
	w.stage(s, e)
	own := w.complete
	w.complete = complete && own
	a.Paths += len(w.targets) - n
	if closerOnly(toks, s, e) || ok && !words && keepsTree(toks, s, e, name) {
		return false
	}
	if !own {
		if words || ok && ruleOf(name, false) != ruleNone {
			a.Unnamed = true
		} else {
			a.Unread = true
		}
	}
	return true
}

// afterProgram is the program a stage past the runner runs: the first word
// programToken names, past a leading then, do, else, elif or `!`, which are
// the shell's and name no program.
func afterProgram(toks []token, s, e int) (string, bool) {
	for s < e {
		k, ok := programToken(toks[s:e], false)
		if !ok {
			return "", false
		}
		name := path.Base(toks[s+k].text)
		switch name {
		case "then", "do", "else", "elif", "!":
			s += k + 1
			continue
		}
		return name, true
	}
	return "", false
}

// closerOnly reports a stage of nothing but the words that close a compound
// command -- fi, done, esac, `}` -- and separators, which run nothing.
func closerOnly(toks []token, s, e int) bool {
	for j := s; j < e; j++ {
		t := toks[j]
		if t.meta && t.text == ")" {
			continue
		}
		if t.meta || t.quotedAt >= 0 {
			return false
		}
		switch t.text {
		case "fi", "done", "esac", "}":
		default:
			return false
		}
	}
	return true
}

// keepsTree reports a stage past the runner, with no word that writes, whose
// program writes no file of itself: one that reads or only prints
// (readsOrPrints), true, false or `:`, or a git subcommand that leaves the
// work tree as it is (gitKeeps). Git's own hooks are not read: a commit's
// pre-commit hook that rewrites a file reads as writing nothing.
func keepsTree(toks []token, s, e int, name string) bool {
	switch {
	case readsOrPrints(name), name == "true", name == "false", name == ":":
		return true
	case name != "git":
		return false
	}
	seen := false
	for j := s; j < e; j++ {
		t := toks[j]
		if t.meta {
			continue
		}
		if !seen {
			seen = path.Base(t.text) == "git"
			continue
		}
		switch {
		case strings.HasPrefix(t.text, "--output"):
			return false
		case strings.HasPrefix(t.text, "-"):
			continue
		}
		_, keeps := gitKeeps[t.text]
		return keeps
	}
	return false
}

// gitKeeps are the git subcommands that write only inside .git, which the
// walk skips, or nothing: a word added is a rules change (RulesVersion).
var gitKeeps = map[string]struct{}{
	"add": {}, "commit": {}, "push": {}, "diff": {}, "status": {}, "log": {}, "show": {},
}
