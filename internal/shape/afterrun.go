package shape

import (
	"path"
	"slices"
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
// on the line. So is a perl or a sed no word arms as an editor whose program
// text is not read as one that only prints (scriptMayWrite): `perl -e unlink`,
// `perl fix.pl`, `sed 's/x/y/w out'`.
//
// A stage that writes nothing of itself does nothing here (keepsTree), nor
// does one WrittenPaths reads as writing nothing. A line whose program the
// walk cannot name reads Unread wherever a stage runs after the runner.
//
// A line the parser refuses is read from its first run (runStage), and where
// that is a shell's -c, the -c line's own stages past its run count too, read
// as that line alone would be, one level down (shellLineAfterRun, card -C
// ORDER). A nil AfterRun means that nothing stands past the run, and nothing
// else: where the stages past it are not all read, or the text a shell runs
// is not, it is Unread (rules version 29), beside the count of the targets
// the stages past the run do name.
//
// A count and two bits: no word of the line leaves the package through it.
type AfterRun struct {
	Paths   int  `json:"paths"`
	Unnamed bool `json:"unnamed"`
	Unread  bool `json:"unread"`
}

// afterRun reads p's line past runner group g's first start when the group
// appears more than once (so a skipped retry cannot hide an earlier post-run
// write), skipping later occurrences of the same runner group when they carry
// no write words; otherwise past its last start; nil where no stage runs after
// that runner's pipeline.
func (p *lineParser) afterRun(g int) *AfterRun {
	if len(p.runners[g].starts) > 1 {
		return p.afterRunPast(pipelineEnd(p.toks, p.runners[g].starts[0]), p.runners[g].starts[1:])
	}
	return p.afterRunFrom(p.runners[g].last)
}

// wrapperAfterRun reads a line that names no runner past the pipeline of its
// first command that launches (launchStage), a wrapper whose output a
// runner's row may read (item 11a2); nil where no command launches or no
// stage runs after that pipeline. The first launch and not the last: the
// row may be any launch's output, so each stage past the first may have
// run after the run the row read. Where that launch is a shell reading its
// standard input (readsStdin), a here-document or a pipe feeds it, and what it
// runs is text no word of the line names: Unread, joined with the stages past
// its pipeline (rules version 29).
func (p *lineParser) wrapperAfterRun() *AfterRun {
	s, c, ok := launchStage(p.reading, p.toks, p.py, p.depth)
	if !ok {
		return nil
	}
	after := p.afterRunFrom(s)
	if readsStdin(c) {
		return joinAfter(&AfterRun{Unread: true}, after)
	}
	return after
}

// shellLineAfterRun is the after_run of a line the masked parser refuses
// (maskedRun), read from its first run (runStage): the first stage that
// launches (launchStage) or that a runner list names, as lineParser.runner
// reads one. `bash -c "pytest -q" && sed -i s/a/b/ src/a.py` (card -C ORDER of
// 11-27) and the same behind `timeout DURATION` or `time [-p]` (shellPast, as
// the launch rule steps past them) are the first of them: the parser does not
// look into a -c line (runsShellLine), so the line names no runner and its
// status_masked stays null, but it launches, a runner's row may read its
// output, and what runs past that launch ran after the run, as a wrapper's
// stages did (item 11a2, wrapperAfterRun). depth is the line's own, 0 for a
// call's line.
//
// Where the first run is a shell's -c line that is read (shellLine) and runs
// something past its own run (lineAfterRun), every stage past the shell's
// stage came after the run too, a pipe's included, and the counts add
// (joinAfter): the -c line's targets stand after the stage's own in
// written_paths (shellLineTargets), so they and the targets of the stages past
// it are the list's last entries together. Elsewhere it is read past the run's
// pipeline, as wrapperAfterRun reads.
//
// Nil only where nothing stands past the run: where the line cannot be read,
// where no stage launches or is a runner's, and where the stages past the run
// run nothing (closerOnly: the `done` or `fi` that ends a compound command
// does not stand past a run). Where the stages past the run are not all read
// (quietTail: a launch, a runner, or a stage the parser or the launch reading
// refuses, another -c among them), that stage may hold the run a row read and
// the line does not say which: Unread, and the targets the stages past the run
// name are counted as well, as they are where the tail is quiet. Unread alone
// is not enough: verify reads it only beside a call_state of "moved", and
// call_state is null where a walk is missing (a large repository) or where
// nothing moved but a folder was skipped; and a count taken from the -c line
// alone would place the wrong entries of written_paths after the run, as the
// tail's targets stand last. So is the first run's own text where it is not
// read (innerAfterRun): a -c line the shell expands or the depth or the reading
// refuses, and a shell that reads its standard input, Unread with no count, as
// no word of the line names what it writes. A run inside the text of eval or
// trap at the head of the line stays unread: a named limit, as do eval, trap,
// an expanded -c line and a shell on its input where call_state is null. A
// stage of xargs is no limit: it is a word that may write (inlineWriters), so
// it is Unnamed, which verify counts with no call_state.
// Before rules version 29 these read nil, which verify read as nothing past
// the run (card -C ORDER, item 11a2). The line is the reading's, the one the
// parser that refused it read (listReading), and the -c line is read in its
// set, once for the launch rule and this walk both (listReading.of).
func shellLineAfterRun(reading *listReading, depth int) *AfterRun {
	cmd := reading.cmd
	if controlByte(cmd) {
		return nil
	}
	toks, err := reading.tokens()
	if err != nil {
		return nil
	}
	// A Python file launches on a call's own line only (keptPython), as
	// launches reads it, so its first launch here is the line's.
	py := depth == 0 && reading.python()
	s, c, ok := runStage(reading, toks, py, depth)
	if !ok {
		return nil
	}
	inner := innerAfterRun(reading, c, depth)
	from := pipelineEnd(toks, s)
	if inner != nil {
		_, from = stageEnd(toks, s)
	}
	from = pastClosers(toks, from)
	p := &lineParser{toks: toks, depth: depth, reading: reading}
	after := p.afterRunPast(from, nil)
	if from < len(toks) && !quietTail(reading, toks[from:], py, depth) {
		after = joinAfter(after, &AfterRun{Unread: true})
	}
	return joinAfter(inner, after)
}

// runStage is launchStage widened by the stages the test list and the launcher
// rows name: the stage of toks's first command that launches (launch, and with
// py a Python file) or that is a run a row may have read (onRunnerList: a test
// row or a launcher row, not a linter or a plain build), and that command;
// false where no command read before the reading stops does either.
// A run that stands before the first launch (`trap "echo bye" EXIT; go test
// ./...; cp a b; ./deploy.sh`) is the run a row may have read, and what stands
// past it ran after it. toks are line's, whose set a shell's -c line is read
// in (launch), and depth the line's own.
func runStage(line *listReading, toks []token, py bool, depth int) (stage int, c Command, ok bool) {
	stage = -1
	eachCommand(toks, true, func(d Command, s int) bool {
		if launch(line, d, depth) || py && pythonFile(d) || onRunnerList(toks, s) {
			stage, c = s, d
			return true
		}
		return false
	})
	return stage, c, stage >= 0
}

// onRunnerList reports whether the stage that starts at toks[s] is a run a
// row may have read the result of: its program, past the shell's reserved
// words, past `timeout DURATION` and `time [-p]` (runnerPrefix), is on a row
// of the test list, or on a launcher row (launcherRows: make, npm run, mvn,
// gradle and the like, which run the tests as well as other work). The list
// that names the words first decides, as lineParser.runner reads them
// (runnerMatch). A lint, typecheck or scan row, and a build row that is no
// launcher, are not the run: their output holds no test result, and a line
// that cleans or builds in front of the tests (`go vet ./... && ./run-tests.sh
// && ...`) has its first run at the tests. The calls the parser makes, over
// tokens it has not parsed.
func onRunnerList(toks []token, s int) bool {
	e, _ := stageEnd(toks, s)
	b := s
	for b < e && !toks[b].meta && toks[b].quotedAt < 0 && reservedWord(toks[b].text) {
		b++
	}
	if b >= e {
		return false
	}
	k, ok := programToken(toks[b:e], false)
	if !ok {
		return false
	}
	i := b + k
	ri, name, ok := runnerPrefix(toks[:e], i, path.Base(toks[i].text))
	if !ok {
		return false
	}
	for n := range runnerLists {
		l := &runnerLists[n]
		if r, _, _, _ := runnerMatch(toks, ri, name, e, l.rows); r >= 0 {
			// The list that names the words first decides, as in the parser.
			return l.kind == RunnerTest || l.kind == RunnerBuild && slices.Contains(launcherRows, l.names()[r])
		}
	}
	return false
}

// innerAfterRun is what the command c, the first run of a line read in
// reading at depth, runs past its own run, where c is a shell. A shell's -c
// line is read as lineAfterRun reads one (shellLine, in the reading's set);
// where it is not read -- a word the shell expands, a depth or an operand
// shellLine refuses, a line the reading cannot take -- it is Unread, with no
// count, and so is a shell that reads its standard input (readsStdin), whose
// text no word of the line names. Nil where c is no shell, a shell on a file,
// or a shell whose -c line runs nothing past its own run.
func innerAfterRun(reading *listReading, c Command, depth int) *AfterRun {
	at, isShell := shellPast(c)
	if !isShell {
		return nil
	}
	_, cline, runs := shellOperand(c.Words[at+1:])
	if !runs {
		return nil
	}
	if !cline {
		if readsStdin(c) {
			return &AfterRun{Unread: true}
		}
		return nil
	}
	line, ok := shellLine(c, depth)
	if !ok || controlByte(line) {
		return &AfterRun{Unread: true}
	}
	inner := reading.of(line)
	if _, err := inner.tokens(); err != nil {
		return &AfterRun{Unread: true}
	}
	return lineAfterRun(inner, depth+1)
}

// readsStdin reports a shell, read past its prefix (shellPast), that runs no
// -c line and names no file: its commands come from its standard input, a
// here-document or a pipe (`bash <<'E'`, `printf '...' | bash`, `sh -`, `sh
// -s`), which shellLaunch reads as a launch.
func readsStdin(c Command) bool {
	at, ok := shellPast(c)
	if !ok {
		return false
	}
	args := c.Words[at+1:]
	first, cline, runs := shellOperand(args)
	return runs && !cline && (first >= len(args) || args[first] == "-")
}

// pastClosers is the index of the first stage from the stage at from on that
// is not a closer alone (closerOnly), len(toks) where none stands: the `done`
// or `fi` that ends a compound command a run stands in runs nothing past it.
func pastClosers(toks []token, from int) int {
	for from < len(toks) {
		e, next := stageEnd(toks, from)
		if !closerOnly(toks, from, e) {
			break
		}
		from = next
	}
	return from
}

// lineAfterRun is what a line a shell's -c runs does past its own run, read
// at depth as statusMasked reads a call's line: past the one runner whose
// status it hides, else past the last runner whose status reaches it, else
// past its first launch (wrapperAfterRun), and where the parser refuses it,
// as shellLineAfterRun reads a line one level further down. Nil where no
// stage runs past that run; Unread where two runners hide theirs, as no one
// run is the one a row read and what stands past either is not placed (rules
// version 29, where it was nil), with the targets past the first of them
// counted, so that a count is there where call_state is null. No digest is
// asked for: the -c line's runner is kept nowhere, so where its words digest
// is no question here. The line is the reading's, in the set of the line whose
// -c runs it (listReading.of).
func lineAfterRun(reading *listReading, depth int) *AfterRun {
	p, _, hidden, reach, ok := maskedRun(reading, nil)
	if !ok {
		return shellLineAfterRun(reading, depth)
	}
	p.depth = depth
	switch {
	case len(hidden) == 1:
		return p.afterRun(hidden[0])
	case len(hidden) > 1:
		return joinAfter(p.afterRun(hidden[0]), &AfterRun{Unread: true})
	case reach >= 0:
		return p.afterRun(reach)
	}
	return p.wrapperAfterRun()
}

// quietTail reports a line's stages from a launch on, toks, that the parser
// reads (parseLine) with no runner on them, namesRunner's reading, and that
// launch nothing, read to their end (eachCommand); with py, a Python file
// launches, as on the line launchStage read with py. toks are line's, whose
// set a shell's -c line is read in (launch), and depth the line's own.
func quietTail(line *listReading, toks []token, py bool, depth int) bool {
	p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}}
	if _, ok := p.parseLine(); !ok || len(p.runners) > 0 {
		return false
	}
	quiet := true
	read := eachCommand(toks, true, func(c Command, _ int) bool {
		if launch(line, c, depth) || py && pythonFile(c) {
			quiet = false
			return true
		}
		return false
	})
	return quiet && read
}

// joinAfter is the after_run of a -c line's stages past its own run, inner,
// and of the stages past the shell's stage, outer, which ran after them:
// their paths stand last in written_paths in that order, so the counts add.
func joinAfter(inner, outer *AfterRun) *AfterRun {
	switch {
	case inner == nil:
		return outer
	case outer == nil:
		return inner
	}
	return &AfterRun{
		Paths:   inner.Paths + outer.Paths,
		Unnamed: inner.Unnamed || outer.Unnamed,
		Unread:  inner.Unread || outer.Unread,
	}
}

// afterRunFrom reads p's line past the pipeline of the stage that holds
// token start; nil where no stage runs after it.
func (p *lineParser) afterRunFrom(start int) *AfterRun {
	return p.afterRunPast(pipelineEnd(p.toks, start), nil)
}

// pipelineEnd is the index the first stage past the pipeline of the stage
// that holds token start starts at: past every stage a pipe joins on.
// len(toks) where none stands past it.
func pipelineEnd(toks []token, start int) int {
	for s := start; s < len(toks); {
		e, next := stageEnd(toks, s)
		if e == next || e >= len(toks) || toks[e].text != "|" {
			return next
		}
		s = next
	}
	return len(toks)
}

// afterRunPast reads p's line from the stage that starts at token end on,
// with the line's target walk at p's depth; nil where none of those stages
// runs anything. ownStarts holds later stage indices that belong to the same
// runner group as the first run (afterRun): a later quiet repeat of that
// runner itself is not a post-run write, while any intervening stage or any
// stage with write words is still read. They are in line order, as the stages
// are, so the two are walked together.
func (p *lineParser) afterRunPast(end int, ownStarts []int) *AfterRun {
	toks := p.toks
	if end >= len(toks) {
		return nil
	}
	a := &AfterRun{}
	var w *targetWalk
	if i, ok := programToken(toks, false); ok {
		if i, ok = pastDirectoryChange(toks, i, false); ok {
			w = &targetWalk{toks: toks, prog: i, complete: true, depth: p.depth, reading: p.reading}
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
		for len(ownStarts) > 0 && ownStarts[0] < s {
			ownStarts = ownStarts[1:]
		}
		if len(ownStarts) > 0 && ownStarts[0] == s && !stageMayWrite(toks, s, e) {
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
	at, name, ok := afterProgram(toks, s, e)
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
	if ok {
		// The program a launcher runs is the stage's, as the target walk reads
		// it (targetWalk.stage): `uv run perl -e unlink` is perl's text, and
		// read under the launcher's name it was never asked of (RT6-1b M1).
		if at, name = unwrapped(toks, at, name, e); scriptMayWrite(toks, at, e, name) {
			a.Unread = true
		}
	}
	return true
}

// afterProgram is the program a stage past the runner runs, its token and
// its name: the first word programToken names, past a leading then, do,
// else, elif or `!`, which are the shell's and name no program.
func afterProgram(toks []token, s, e int) (int, string, bool) {
	for s < e {
		k, ok := programToken(toks[s:e], false)
		if !ok {
			return 0, "", false
		}
		name := path.Base(toks[s+k].text)
		switch name {
		case "then", "do", "else", "elif", "!":
			s += k + 1
			continue
		}
		return s + k, name, true
	}
	return 0, "", false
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
//
// The stage is read to its end, past the subcommand: diff, log and show
// write their output to the file --output names (`git diff --output=src/a.py`,
// `git log -p --output src/a.py`), so that word anywhere in the stage is a
// write, and read only up to the subcommand it was never reached (RT6-1b H3).
// Any word that starts --out counts: whether git takes a shortened --output
// (--outp=) was not measured, and --output-indicator-new and its kin, which
// write nothing, read as a write with it: the over-claim.
func keepsTree(toks []token, s, e int, name string) bool {
	switch {
	case readsOrPrints(name), name == "true", name == "false", name == ":":
		return true
	case name != "git":
		return false
	}
	seen, kept := false, false
	for j := s; j < e; j++ {
		t := toks[j]
		switch {
		case t.meta:
		case !seen:
			seen = path.Base(t.text) == "git"
		case strings.HasPrefix(t.text, "--out"):
			return false
		case kept, strings.HasPrefix(t.text, "-"):
		case !onExact(t.text, gitKeeps):
			return false
		default:
			kept = true
		}
	}
	return kept
}

// gitKeeps are the git subcommands that write only inside .git, which the
// walk skips, or nothing: a word added is a rules change (RulesVersion).
var gitKeeps = []string{
	"add", "commit", "push", "diff", "status", "log", "show",
}
