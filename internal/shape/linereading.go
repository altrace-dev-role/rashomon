package shape

// listReading is one line's tokenizeList reading, made the first time a walk
// asks for it and shared by every later walk of the same line (card RES29):
// the python body, the masked-status parser, the after_run of a line it
// refuses and the launch rule, so Derive lexes a line three times whichever
// of them run. No walk writes into the tokens, so sharing them changes no
// reading.
//
// The readings one call makes are one set, keyed by the line (card RES29b):
// a walk that meets another line, the line a shell's -c runs, asks the
// reading it holds for that line's (of), so the launch rule, the after_run
// and the targets of a -c line read it once between them, as the call's own
// line is read once. The set is made by the first such ask and lives as long
// as the call's readings do; nothing outside the call holds it.
type listReading struct {
	cmd      string
	set      *lineSet
	toks     []token
	err      error
	launched [maxLaunchDepth + 1]known
	runner   known
	levels   uint8
	done     bool
	py       bool
	pyDone   bool
	written  bool
	dropped  bool
}

// known is a yes or no that is found once.
type known struct{ read, yes bool }

// is k's answer, which find gives the first time it is asked.
func (k *known) is(find func() bool) bool {
	if !k.read {
		k.yes, k.read = find(), true
	}
	return k.yes
}

// lineSet is the readings one call makes, by the line: its own and those of
// the lines a shell's -c runs. left is how many tokens those lines may still
// have between them, maxTokens for a call: the bound on one line (RES-9) held
// each of them alone, and a call of 42 lines just under it had 2.8 million
// tokens lexed, by each of its walks. The call's own line has its own bound.
// cut says one of them went on past what was left, so what it runs is
// unknown rather than absent.
type headReading struct {
	toks []token
	err  error
}

type lineSet struct {
	root  *listReading
	lines map[string]*listReading
	heads map[*listReading]headReading
	left  int
	cut   bool
}

func (r *listReading) within() bool { return r.set != nil && r != r.set.root }

// tokens is tokenizeList(r.cmd), read once; of a line a shell's -c runs, no
// more of it than its set has left (lineSet.read).
func (r *listReading) tokens() ([]token, error) {
	if !r.done {
		if r.within() {
			r.toks, r.err = r.set.read(r.cmd, true)
		} else {
			r.toks, r.err = tokenizeList(r.cmd)
		}
		r.done = true
	}
	return r.toks, r.err
}

// firstBody is r's line up to its first here-document's body, as the program
// search reads it (toFirstBody), read once: what the target walk reads of a
// line whose bodies tokens cannot place. Of a line a shell's -c runs it is one
// more reading, and is held to what the set has left as tokens is.
func (r *listReading) firstBody() ([]token, error) {
	if !r.within() {
		return toFirstBody(tokenizeProgram(r.cmd))
	}
	if h, ok := r.set.heads[r]; ok {
		return h.toks, h.err
	}
	toks, err := toFirstBody(r.set.read(r.cmd, false))
	if r.set.heads == nil {
		r.set.heads = map[*listReading]headReading{}
	}
	r.set.heads[r] = headReading{toks: toks, err: err}
	return toks, err
}

// read is tokenizeList(line), or without docs tokenizeProgram(line), held to
// what the set has left, which it is charged to: a token at least, so that
// lines of nothing end too. A line that goes on past it ends in errTokenBound,
// as one past maxTokens does.
func (s *lineSet) read(line string, docs bool) ([]token, error) {
	if s.left <= 0 {
		s.cut = true
		return nil, errTokenBound
	}
	toks, err := lexTo(joinLines(line, true), true, docs, s.left)
	toks, err = boundedTo(toks, err, s.left)
	s.left -= max(len(toks), 1)
	s.cut = s.cut || err == errTokenBound
	return toks, err
}

// cutWithin reports whether a line a shell's -c runs was read only in part, or
// not at all, for the call's lines together being past their bound.
func (r *listReading) cutWithin() bool { return r.set != nil && r.set.cut }

// python is keptPython(r.cmd), read once: the launch rule, the after_run and
// the masked status each ask it of the same line, and each used to lex the
// line again. deriveCut sets it for the call's own line from the program
// search it has already made, so a line that holds the word python costs no
// lex of its own (TestRES29_APythonLineCostsNoMoreThanItsMisspelling).
func (r *listReading) python() bool {
	if !r.pyDone {
		r.py, r.pyDone = keptPython(r.cmd, "", false), true
	}
	return r.py
}

// of is line's reading in r's set: r itself for r's own line, otherwise the
// one the set keeps, or a new one, which it keeps from then on.
//
// The first ask makes the set and reads into it every line the call's own runs
// by a shell's -c (readLines), before any walk has asked for one. What each has
// left to it then follows from the call's line alone. Charged as the walks came
// to them it followed from the walk, and Derive's launch rule reads lines that
// WrittenPaths does not (shellLine): the two ended at different lines, and an
// AfterRun's Paths counts entries of the other's list.
func (r *listReading) of(line string) *listReading {
	if line == r.cmd {
		return r
	}
	if r.set == nil {
		r.set = &lineSet{root: r, lines: map[string]*listReading{r.cmd: r}, left: maxTokens}
		r.readLines(0)
	}
	o, ok := r.set.lines[line]
	if !ok {
		o = &listReading{cmd: line, set: r.set}
		r.set.lines[line] = o
	}
	return o
}

// readLines reads into r's set each line that r's, at depth, runs by a shell's
// -c, in line order, each with the lines it runs in turn before the next, down
// to maxLaunchDepth: the lines the launch rule and the target walk read, with
// those only the first of them does. A line met again no higher up is not
// walked again.
func (r *listReading) readLines(depth int) {
	levels := uint8(1 + maxLaunchDepth - depth)
	if levels <= r.levels {
		return
	}
	r.levels = levels
	toks, err := r.tokens()
	if err == errUncertain {
		toks, err = r.firstBody()
	}
	if err != nil || depth >= maxLaunchDepth {
		return
	}
	for s := 0; s < len(toks); {
		e, next := stageEnd(toks, s)
		if line, ok := shellRuns(toks, s, e); ok {
			r.of(line).readLines(depth + 1)
		}
		s = next
	}
}

// shellRuns is the line the stage toks[s:e] runs by a shell's -c, as the launch
// rule finds it (launch, shellLaunch): past the shell's reserved words and the
// shell's prefix (shellPast), whether or not the shell expands it. A stage of
// another program costs no Command.
func shellRuns(toks []token, s, e int) (string, bool) {
	for s < e && !toks[s].meta && toks[s].quotedAt < 0 && reservedWord(toks[s].text) {
		s++
	}
	if s >= e || !hasWord(toks[s:e]) {
		return "", false
	}
	k, ok := programToken(toks[s:e], false)
	if !ok || !shellOrPrefix(toks[s+k]) {
		return "", false
	}
	c := commandOf(toks, s+k, e)
	at, ok := shellPast(c)
	if !ok {
		return "", false
	}
	args := c.Words[at+1:]
	first, cline, runs := shellOperand(args)
	if !cline || !runs || first >= len(args) {
		return "", false
	}
	return args[first], true
}

// launchesIn is launchesOf, found once for a line and a depth. With py, which is
// asked of a call's own line alone, it is found each time.
func launchesIn(line *listReading, depth int, py bool) bool {
	if py || depth > maxLaunchDepth {
		return launchesOf(line, depth, py)
	}
	return line.launched[depth].is(func() bool { return launchesOf(line, depth, false) })
}

// namesRunner is runnerNamed, found once for a line.
func namesRunner(line *listReading) bool {
	return line.runner.is(func() bool { return runnerNamed(line) })
}
