package shape

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// PrintedStatusRulesVersion is the first RulesVersion at which a masked
// runner's exit status, where the line printed it, is read from the output
// (STATUS-PROBE, FALSE-FIRE1): gate_output printed_pass or printed_fail. A
// reader that takes an outcome from those words asks this of the record first.
const PrintedStatusRulesVersion = 12

// PrintedStatus is the exit status a line printed for the runner whose status
// it hid (STATUS-PROBE): `make check 2>&1; echo "EXIT: $?"` returns echo's 0
// whether make failed or not, and prints make's status on a line of its own.
// ok is false wherever the output does not say it for certain:
//
//   - The line hides exactly one runner's status (statusMasked's reading, on
//     the same parse), no hiding flag stands on it, and every run of it is a
//     command of the line's top-level list, alone or last of an and-or list.
//   - A printed non-zero status is read wherever the run stands: it is the
//     runner's, or the status of a guard that kept the runner from running,
//     and the run did not pass either way. A printed 0 is read only where a
//     skipped runner could not have left it (zeroReads): for a run alone in
//     its list item, always; right after ||, never, in any form, as the shell
//     skips the runner exactly when what stands before it ended 0; last after
//     &&, through $? or NAME=$?, always, as a skipped runner leaves the
//     non-zero status of the list; and last after &&, through
//     ${PIPESTATUS[n]} or ${pipestatus[n]}, only where every pipeline before
//     it in the list is one plain command (plainGuards). The array is that of
//     the last pipeline that ran, and a skipped runner leaves its guard's: a
//     guard that is a pipe can hold a 0 in its first place, ! leaves the
//     status it negates, zsh's [[ ]] and an assignment alone leave the array
//     as it was, and a compound command is not looked into.
//   - A run's status is printed by an `echo` with no redirection (a flag
//     is a word of the template, which echo does not print): as $? or ${PIPESTATUS[n]} (bash, from 0) or
//     ${pipestatus[n]} (zsh, from 1) in the command right after the run, the
//     index the runner's stage; or as $NAME where the command right after the
//     run is NAME=$? and nothing else on the line names NAME. Each variable is
//     empty in the other shell, so a reading for the wrong shell prints no
//     digits and reads nothing.
//   - The echo's whole output line is its words joined by single spaces with
//     each status a run of one to three digits: the echo's text is the
//     template, read in memory and never kept, and a line of output reads only
//     where it is that template from its first byte to its end. Any other
//     expansion, a $ the shell prints as it is ('$?', \$?), a backslash or a
//     glob character in an echo's words, and the echo gives no template, so
//     text the runner itself printed, or a log a later tail printed, is never
//     read in the echo's place.
//   - The last run of the runner decides, as a later run of the same runner
//     supersedes an earlier one in the record. Its status must be printed;
//     a run printed on two lines with different digits, or any other run's,
//     reads nothing.
//
// The digits are the status: 0 passed, any other failed. Only that bit is
// recorded (gate_output.kind); neither the digits nor any word of the line is.
func PrintedStatus(toolName string, toolInput json.RawMessage, out []byte) (code int, ok bool) {
	if verbForTool(toolName) != VerbExecute {
		return 0, false
	}
	cmd, isShell := commandField(toolInput)
	if !isShell {
		return 0, false
	}
	pshaped, perr := tokenizeProgram(cmd)
	uncertain := perr == errUncertain || perr == errTokenBound
	p, body, hidden, _, ok := maskedRun(&listReading{cmd: cmd}, pshaped[:leadingFold(pshaped, uncertain)])
	if !ok || len(hidden) != 1 {
		return 0, false
	}
	lines, last, ok := p.printedLines(body, hidden[0])
	if !ok || len(lines) == 0 {
		return 0, false
	}
	return readPrinted(lines, last, out, true)
}

// LaunchPrintedStatus is the exit status a line that names no runner printed
// for the script, target or Python file it launched (launch, pythonFile):
// `bash run-tests.sh; echo "EXIT: $?"`, `tox -e py312; echo "EXIT: $?"`,
// `python3 run_tests.py; echo "EXIT: $?"`. It reads as PrintedStatus
// reads a hidden runner's, with every command of the line that launches
// standing as the one runner (launchGroup): each run of it a command of the
// line's top-level list, alone or last of an and-or list, its status printed by an
// echo right after it or through NAME=$?, the last run's status deciding. ok
// is false wherever PrintedStatus's rules do not hold, on a line that names a
// runner (PrintedStatus's own), on one with a shell's -c (not parsed), and on
// one that launches nothing.
//
// The post hook asks it only to refuse a wrapper's pass read under a failing
// status (gateout.PassAndPrintedFail), so a status it does not read leaves
// the read as the same line with no echo leaves it, and no reading of it
// moves a call toward a pass. Only that bit leaves the call; neither the
// digits nor any word of the line is kept. A printed 0 is read wherever the
// run stands, as before PrintedStatus asked where it stands (zeroReads): a 0
// it read or left unread moves no call, and a non-zero it stopped reading
// would move one toward a pass.
func LaunchPrintedStatus(toolName string, toolInput json.RawMessage, out []byte) (code int, ok bool) {
	if verbForTool(toolName) != VerbExecute {
		return 0, false
	}
	cmd, isShell := commandField(toolInput)
	if !isShell || controlByte(cmd) {
		return 0, false
	}
	py := keptPython(cmd, "", false)
	if !py && !launchWord(cmd) {
		return 0, false
	}
	reading := &listReading{cmd: cmd}
	toks, err := reading.tokens()
	if err != nil {
		return 0, false
	}
	p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}, py: py, reading: reading}
	body, ok := p.parseLine()
	if !ok || len(p.runners) != 0 {
		return 0, false
	}
	g, ok := p.launchGroup(false)
	if !ok {
		return 0, false
	}
	lines, last, ok := p.printedLines(body, g)
	if !ok || len(lines) == 0 {
		return 0, false
	}
	return readPrinted(lines, last, out, false)
}

// launchGroup adds one runner group to a parsed line that names no runner
// and marks as its runs the simple commands that launch (launch, at the
// line's own depth, and with p.py a Python file, read as launchStage reads
// the line): the group
// printedLines walks for a launch's printed status. ok is false where no
// command launches, or where a stage that launches holds no simple command
// of the parse (one the parser read as something else). A launch nested in
// a compound or a loop is marked too, so printedLines, which reads runs on
// the top-level list only, refuses the line rather than miss one. With
// limited the group is only the launches behind a time limit (launchLimitOf),
// no Python file among them, the runs whose status ownsStatus asks for
// (LaunchLimit). The work is one pass over the tokens and one over the
// simple commands, whatever the count of stages that launch.
func (p *lineParser) launchGroup(limited bool) (int, bool) {
	g := len(p.runners)
	group := runnerGroup{last: -1}
	found := true
	// next is the first simple command not yet behind a stage that launched.
	// The parser appends p.simples as it goes forward over the tokens, so
	// their starts rise, and eachCommand's stages rise too: the simple
	// command of a stage is at or after the one of the stage before, and the
	// search goes on from there, not from the line's first command again.
	next := 0
	eachCommand(p.toks, true, func(c Command, s int) bool {
		runs := launch(p.reading, c, 0)
		if limited {
			_, behind := launchLimitOf(c)
			runs = runs && behind
		} else {
			runs = runs || p.py && pythonFile(c)
		}
		if !runs {
			return false
		}
		e, _ := stageEnd(p.toks, s)
		for next < len(p.simples) && p.simples[next].start < s {
			next++
		}
		var hit *simple
		if next < len(p.simples) && p.simples[next].start < e {
			hit = p.simples[next]
		}
		if hit == nil || hit.op != opOther {
			found = false
			return true
		}
		hit.op, hit.runner = opRunner, g
		group.starts = append(group.starts, hit.start)
		group.last = hit.start
		return false
	})
	if !found || len(group.starts) == 0 {
		return 0, false
	}
	p.runners = append(p.runners, group)
	return g, true
}

// StatusHidden reports a status_masked that says the line hid a runner's
// status: test or build, not none and not null.
func StatusHidden(masked *string) bool {
	return masked != nil && (*masked == MaskedTest || *masked == MaskedBuild)
}

// probeLine is one echo's output line as a template: lits[0], a status, lits[1],
// ..., lits[n]. runs[k] is the run of the runner whose status the k-th hole
// prints, in line order from 0, or -1 for another command's status, whose
// digits are matched and not read. zero[k] says that a 0 printed in the k-th
// hole is its run's own, where the run stands (zeroReads.reads).
type probeLine struct {
	lits []string
	runs []int
	zero []bool
}

// printedLines walks the line's top-level list for the runs of runner group g
// and the echoes that print their status: the templates, and the index of the
// last run. ok is false where a run is not where PrintedStatus reads one.
func (p *lineParser) printedLines(body list, g int) (lines []probeLine, last int, ok bool) {
	var (
		runs = 0
		// prev is the run whose status the next command reads as $?, -1 where
		// the item before was not a run; stage and stages are its pipe's.
		prev, stage, stages = -1, 0, 0
		vars                = map[string]int{}
	)
	// zeros[r] is where run r stands, for what a 0 printed for it proves.
	zeros := make([]zeroReads, 0, len(p.runners[g].starts))
	for _, it := range body.items {
		k, n, z, holds, ok := p.runIn(it, g)
		if !ok {
			return nil, 0, false
		}
		if holds {
			prev, stage, stages = runs, k, n
			zeros = append(zeros, z)
			runs++
			continue
		}
		run, rStage, rStages := prev, stage, stages
		prev = -1
		c := soleSimple(it)
		if c == nil {
			continue
		}
		switch {
		case c.op == opAssign && p.statusAssignment(c):
			// NAME=$? right after a run names that run; any other NAME=$? a
			// status of something else.
			name := c.assigns[0].name
			vars[name] = -1
			if run >= 0 && rStage == rStages-1 && p.namedOnce(name) {
				vars[name] = run
			}
		case c.op == opOther:
			if l, ok := p.echoTemplate(c, run, rStage, rStages, vars, zeros); ok {
				lines = append(lines, l)
			}
		}
	}
	if runs == 0 || runs != len(p.runners[g].starts) {
		return nil, 0, false
	}
	return lines, runs - 1, true
}

// runIn reports whether the list item runs group g, and where it does, the
// runner's stage in the item's last pipeline, that pipeline's length and where
// a 0 printed for the run is the runner's own (zeroReads). ok is false where g
// runs in the item anywhere but as a stage of its last pipeline, unnegated and
// in the foreground, or with a hiding flag on it. An and-or list before that
// pipeline does not refuse the run: maskedRun reads a runner that a || before
// it can skip as one that ran, on the walk where every guard passes, so
// `! [ -d node_modules ] || npm test` reaches here. What stands before the
// pipeline decides only what a printed 0 is worth, as zeroReadsOf says.
func (p *lineParser) runIn(it listItem, g int) (stage, stages int, z zeroReads, holds, ok bool) {
	pipes := it.ao.pipes
	for i, pl := range pipes {
		for k, c := range pl.stages {
			if !p.holds(c, g) {
				continue
			}
			s, isSimple := c.(*simple)
			if !isSimple || s.hides || it.bg || pl.neg || i != len(pipes)-1 || holds {
				return 0, 0, zeroReads{}, false, false
			}
			stage, stages, holds = k, len(pl.stages), true
		}
	}
	if holds {
		z = p.zeroReadsOf(it.ao)
	}
	return stage, stages, z, holds, true
}

// ownsStatus reports that the line's exit status is the status of group g's
// run: the line has one run of g, and it is the last stage of the last
// pipeline of the last item of the list, unnegated and in the foreground
// (runIn), so what stands before it in its and-or list or its list decides
// only whether it ran. Any other place a run of g stands, a second run of g
// anywhere among them, or a run in a compound command, is a status something
// else may set, and reads as false (LaunchLimit).
func (p *lineParser) ownsStatus(body list, g int) bool {
	last, runs := len(body.items)-1, 0
	for k, it := range body.items {
		stage, stages, _, holds, ok := p.runIn(it, g)
		if !ok || holds && (k != last || stage != stages-1) {
			return false
		}
		if holds {
			runs++
		}
	}
	return runs == 1
}

// zeroReads says which readings of a run's status make a 0 printed for it the
// runner's own, by where the run stands in its and-or list: status is $? and
// NAME=$?, array is ${PIPESTATUS[n]} and ${pipestatus[n]}. A printed non-zero
// needs neither: it says the run did not pass wherever it stands.
type zeroReads struct{ status, array bool }

// reads reports whether a 0 read through the array (array) or through $? is
// the runner's own.
func (z zeroReads) reads(array bool) bool {
	if array {
		return z.array
	}
	return z.status
}

// zeroReadsOf is where a 0 printed for the run that ends the and-or list ao is
// the runner's own, as the shell leaves the runner skipped:
//   - alone in the list: it always ran, and both readings are its own;
//   - after ||: the shell skips the runner exactly when what stands before it
//     ended 0, which is the status a skipped runner leaves, so no reading of a
//     0 is the runner's;
//   - after &&: a skipped runner leaves the non-zero status of the list, so $?
//     is the runner's; the array is that of the last pipeline that ran, and
//     only where every pipeline before the runner is one plain command is a
//     skipped runner's place in it the guard's own non-zero (plainGuards).
func (p *lineParser) zeroReadsOf(ao andOr) zeroReads {
	n := len(ao.pipes)
	switch {
	case n == 1:
		return zeroReads{status: true, array: true}
	case ao.ops[n-2] == "||":
		return zeroReads{}
	}
	return zeroReads{status: true, array: p.plainGuards(ao.pipes[:n-1])}
}

// plainGuards reports that every pipeline of pipes is one plain command: one
// stage, not negated, a simple command, and neither [[ ]] nor an assignment
// alone. A command that is plain sets the array to its own status, so a
// runner it skipped finds its non-zero where the runner's own would be. Any
// other can leave a 0 there that is not its status: a pipe's first stage, the
// status a ! negates, the array as it was after zsh's [[ ]] or after a failing
// assignment, a compound command's last pipeline. export, declare and the
// like are plain: a failing one sets the array too.
func (p *lineParser) plainGuards(pipes []pipeline) bool {
	for _, pl := range pipes {
		if pl.neg || len(pl.stages) != 1 {
			return false
		}
		s, ok := pl.stages[0].(*simple)
		if !ok || p.word(s.start, "[[") || p.bareAssignment(s) {
			return false
		}
	}
	return true
}

// bareAssignment reports that c is assignments only (`X=1`), not export or
// declare with an assignment among its words.
func (p *lineParser) bareAssignment(c *simple) bool {
	if c.op != opAssign {
		return false
	}
	ws := p.words(c.start, c.end)
	return len(ws) > 0 && isShellAssignment(p.toks[ws[0]])
}

// soleSimple is the item's command where the item is one simple command in
// the foreground, else nil.
func soleSimple(it listItem) *simple {
	if it.bg || len(it.ao.pipes) != 1 || it.ao.pipes[0].neg || len(it.ao.pipes[0].stages) != 1 {
		return nil
	}
	s, _ := it.ao.pipes[0].stages[0].(*simple)
	return s
}

// statusAssignment reports a command that is one assignment of $?.
func (p *lineParser) statusAssignment(c *simple) bool {
	return len(c.assigns) == 1 && c.assigns[0].val.kind == valStatus && len(p.words(c.start, c.end)) == 1
}

// namedOnce reports that name is assigned by one command of the line and is
// no word of it on its own (`for NAME in`, `read NAME`), so that $NAME where
// it is read holds the status the one assignment gave it. A token names it
// where it is the name, or the name and then `=` or `+=`: counted for every
// name at once, the first time one is asked (named), each token under its own
// text, under what stands before its first `=`, and under that less a closing
// `+`, three keys no two of which are one. Counted again for each name asked,
// a line of n assignments cost n times its tokens.
func (p *lineParser) namedOnce(name string) bool {
	if p.named == nil {
		p.named = make(map[string]int, len(p.toks))
		for _, t := range p.toks {
			p.named[t.text]++
			eq := strings.IndexByte(t.text, '=')
			if eq < 0 {
				continue
			}
			p.named[t.text[:eq]]++
			if before, plus := strings.CutSuffix(t.text[:eq], "+"); plus {
				p.named[before]++
			}
		}
	}
	return p.named[name] == 1
}

// echoTemplate is the output line of c where c is an echo whose words are a
// template PrintedStatus reads (see there): run, its runner's stage and its
// pipe's stages, and vars say which run each status it prints is, and zeros
// where each run so far stands. ok is false for any other command, and for an
// echo none of whose statuses is a run's.
//
// The literal a status ends, or the echo's last word does, is built in one
// buffer (lit) and kept whole: grown a word at a time as a string, an echo of
// n words copied its text n times over. And an echo whose text is past
// maxProbeText gives no template: a status line is a few words, and every
// line of the output is matched against every byte of a template that
// starts as it does (RT6-1b M4).
func (p *lineParser) echoTemplate(c *simple, run, stage, stages int, vars map[string]int, zeros []zeroReads) (probeLine, bool) {
	ws := p.words(c.start, c.end)
	if len(ws) < 2 || len(ws) != c.end-c.start {
		return probeLine{}, false
	}
	if t := p.toks[ws[0]]; t.meta || t.opaque || t.quotedAt >= 0 || t.text != "echo" {
		return probeLine{}, false
	}
	var (
		l     probeLine
		lit   strings.Builder
		text  int // the bytes of the echo's words read so far
		bound bool
	)
	for n, j := range ws[1:] {
		t := p.toks[j]
		if t.meta || t.ticks > 0 || t.litDollar {
			return probeLine{}, false
		}
		if text += len(t.text) + 1; text > maxProbeText {
			return probeLine{}, false
		}
		if n > 0 {
			lit.WriteByte(' ')
		}
		w := t.text
		for w != "" {
			i := strings.IndexByte(w, '$')
			if i < 0 {
				i = len(w)
			}
			if strings.ContainsAny(w[:i], "\\*?[]{}~") {
				return probeLine{}, false
			}
			lit.WriteString(w[:i])
			if i == len(w) {
				break
			}
			r, size := statusRef(w[i:], run, stage, stages, vars)
			if size == 0 || lit.Len() == 0 && len(l.runs) > 0 {
				// Not a status, or two statuses with nothing between them,
				// whose digits no reading can split.
				return probeLine{}, false
			}
			// run and vars name only runs seen so far, so r is -1 or in zeros.
			l.runs = append(l.runs, r)
			l.zero = append(l.zero, r >= 0 && zeros[r].reads(isArrayRef(w[i:])))
			l.lits = append(l.lits, lit.String())
			lit.Reset()
			bound = bound || r >= 0
			w = w[i+size:]
		}
	}
	l.lits = append(l.lits, lit.String())
	return l, bound
}

// The bounds of a printed status's reading (RT6-1b M4). maxProbeText is the
// most bytes of words an echo may hold and still give a template
// (echoTemplate): the lines PrintedStatus is for are `echo "EXIT: $?"` and its
// kin, tens of bytes. maxProbeLines is the most templates one line's output is
// read with (readPrinted): each line of the output is matched against each of
// them, so a megabyte of output under a line of n echoes cost n megabytes of
// compares. An echo past the first gives no template, as one with a glob in
// its words gives none, and a line with more templates than the second has
// its status read from nowhere, as a line with no echo has: read with the
// first sixteen alone, a status a later one printed otherwise would not count
// against it.
const (
	maxProbeText  = 1 << 10
	maxProbeLines = 16
)

// statusRef reads the status reference that opens w: its run (-1 for another
// command's status) and its length, 0 where w opens with no reference
// PrintedStatus reads. run is the run the item before the echo was, -1 for
// none, stage its runner's stage and stages its pipe's length.
func statusRef(w string, run, stage, stages int, vars map[string]int) (int, int) {
	switch {
	case strings.HasPrefix(w, "$?"):
		// $? is the pipe's last stage's status.
		if run >= 0 && stage == stages-1 {
			return run, 2
		}
		return -1, 2
	case isArrayRef(w):
		from := 0
		if w[2] == 'p' {
			from = 1 // zsh counts from 1
		}
		end := strings.Index(w, "]}")
		if end < 0 {
			return 0, 0
		}
		n, err := strconv.Atoi(w[len("${PIPESTATUS["):end])
		if err != nil || n < from {
			return 0, 0
		}
		if run >= 0 && n-from == stage {
			return run, end + 2
		}
		return -1, end + 2
	}
	name, size := "", 0
	if strings.HasPrefix(w, "${") {
		end := strings.IndexByte(w, '}')
		if end < 0 {
			return 0, 0
		}
		name, size = w[2:end], end+1
	} else {
		// The name's bytes are each read once (nameRun): asked again from its
		// start for every byte it grew by (isName), one long name cost its
		// length squared.
		size = 1 + nameRun(w[1:])
		name = w[1:size]
	}
	if r, ok := vars[name]; ok && isName(name) {
		return r, size
	}
	return 0, 0
}

// isArrayRef reports a reference to the status array of the last pipeline that
// opens w: ${PIPESTATUS[ (bash) or ${pipestatus[ (zsh).
func isArrayRef(w string) bool {
	return strings.HasPrefix(w, "${PIPESTATUS[") || strings.HasPrefix(w, "${pipestatus[")
}

// readPrinted reads the status of run last from out with the templates of
// lines (PrintedStatus). Each line of out is matched against each template;
// a run read with two different values reads nothing, nor does a last run
// never read. Where proveZero is set, a 0 is read only when some hole that
// printed it proves the 0 is the run's own (probeLine.zero): the last run
// decides, and an earlier run's 0 that proves nothing does not stop it. A
// non-zero is read without proof. More templates than maxProbeLines read
// nothing.
func readPrinted(lines []probeLine, last int, out []byte, proveZero bool) (int, bool) {
	if len(lines) > maxProbeLines {
		return 0, false
	}
	vals := map[int]int{}
	conflict, proved := false, false
	for len(out) > 0 {
		line := out
		if i := bytes.IndexByte(out, '\n'); i >= 0 {
			line, out = out[:i], out[i+1:]
		} else {
			out = nil
		}
		for _, l := range lines {
			got, ok := l.match(line)
			if !ok {
				continue
			}
			for h, r := range l.runs {
				if r < 0 {
					continue
				}
				if v, seen := vals[r]; seen && v != got[h] {
					conflict = true
				}
				vals[r] = got[h]
				proved = proved || r == last && got[h] == 0 && l.zero[h]
			}
		}
	}
	v, seen := vals[last]
	if conflict || !seen || proveZero && v == 0 && !proved {
		return 0, false
	}
	return v, true
}

// match reads line as the template: each literal in place and each status a
// run of one to three digits no greater than 255, the whole line and nothing
// past it. The first literal is compared before anything is made for the
// statuses: nearly every line of an output is no template's, and each one
// cost an allocation for each template it was tried against. A literal is
// compared as the line's own bytes (startsWith), not through a copy of it.
func (l probeLine) match(line []byte) ([]int, bool) {
	if !startsWith(line, l.lits[0]) {
		return nil, false
	}
	got := make([]int, 0, len(l.runs))
	for k, lit := range l.lits {
		if !startsWith(line, lit) {
			return nil, false
		}
		line = line[len(lit):]
		if k == len(l.runs) {
			break
		}
		n := 0
		for n < len(line) && n < 4 && line[n] >= '0' && line[n] <= '9' {
			n++
		}
		if n == 0 || n > 3 {
			return nil, false
		}
		v, _ := strconv.Atoi(string(line[:n]))
		if v > 255 {
			return nil, false
		}
		got = append(got, v)
		line = line[n:]
	}
	return got, len(line) == 0
}

// startsWith reports lit as the first bytes of line; the conversion of a
// slice compared and not kept copies nothing.
func startsWith(line []byte, lit string) bool {
	return len(line) >= len(lit) && string(line[:len(lit)]) == lit
}
