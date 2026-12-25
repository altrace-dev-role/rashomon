package shape

import (
	"path"
	"strings"
)

// The launch rule (card LAUNCH-ANY1, the manager's ruling of 11-03): which
// shell lines may start a gate's run that no runner list names, read over
// every command of the line, not its first program alone. The record keeps a
// line's first program only, so before this `mkdir -p out && ./run-tests.sh`
// read as mkdir, no wrapper, and its run as no run, while `goslot.sh status`
// and `bash -n x.sh` read as wrappers a line then named as the call a gate
// may have run in (R67 at main e4bb97ee: 28 false "not run after the last
// edit" lines, and 4 lines naming a call that ran nothing).

// maxLaunchDepth bounds how deep a shell's -c line is read for a launch: `sh
// -c 'bash -c "./t.sh"'` is two; a line nested deeper launches nothing that
// is read, since no run is guessed. The same bound holds for what a -c line
// writes and runs past its run (shellLine).
const maxLaunchDepth = 2

// reportWords are a script's first arguments, and a shell's long options,
// that ask it to report, never to run: `goslot.sh status`, `./t.sh --help`.
var reportWords = map[string]bool{
	"status": true, "list": true, "show": true, "help": true, "-h": true, "--help": true, "version": true, "--version": true,
}

// launches reports a shell line one of whose commands, in line order as
// Commands reads them, is a launch (launch): a script, or a shell running a
// script or a line. Where the reading stops (an expanded program word, a
// reading it cannot vouch for) the commands after the stop are unknown, and
// no launch is guessed in them. Cost: a byte scan of the line (launchWord),
// and for a line that passes it the line's reading, which the call's other
// walks share (listReading), and one reading of each -c line it looks into.
func launches(line *listReading) bool {
	return launchWord(line.cmd) && launchesIn(line, 0, false)
}

// pyLaunches reports a line whose record names python (keptPython) one of
// whose commands is a launch or a Python file (pythonFile): the hooks'
// reading beside launches (Shape.HookLaunch), never kept. Where it holds,
// launches' reading is inside it, since py only adds Python files. Cost:
// none for the word python (listReading.python reads it once, from the
// program search deriveCut made), and on a line whose record names python
// the reading launches shares.
func pyLaunches(line *listReading) bool {
	return line.python() && launchesIn(line, 0, true)
}

// launchesOf is launches without the byte scan, at a -c line's depth. It
// reads past a stage of assignments alone, as Commands does not. py is
// keptPython's answer for a call's own line, where a Python file launches
// too; a -c line's is false. Its walks ask launchesIn, which keeps the answer.
func launchesOf(line *listReading, depth int, py bool) bool {
	cmds, _ := commands(line, true)
	for _, c := range cmds {
		if launch(line, c, depth) || py && pythonFile(c) {
			return true
		}
	}
	return false
}

// launchStage is the index the stage of toks's first command that launches
// (launch, and with py a Python file, as launchesIn reads a call's own line)
// starts at, and that command; false where no command read before the reading
// stops launches. toks are line's, whose set a shell's -c line is read in
// (launch), and depth the line's own, 0 for a call's: read at 0 on a -c line,
// a shell two lines below the deepest one read was the launch the launch rule
// had not found.
func launchStage(line *listReading, toks []token, py bool, depth int) (stage int, c Command, ok bool) {
	stage = -1
	eachCommand(toks, true, func(d Command, s int) bool {
		if launch(line, d, depth) || py && pythonFile(d) {
			stage, c = s, d
			return true
		}
		return false
	})
	return stage, c, stage >= 0
}

// pythonFile reports a command whose program is a python interpreter
// (pythonName: python, python3, python3.12) run on a file (card PY-FILE of
// 11-27): its first operand, read past python's options, with no report word
// after it, as a script's first argument is read (reportWords). -c and -m
// name no file: a line the call carries, or a module (`python3 -m pytest` is
// pytest's row, `python3 -m nox -s tests` a target launch, unwrappedIn), and
// their reads stay their own. Nor do -, standard input, and -h, -?, -V and
// the --help and --version words, which ask python to report. -W and -X take
// a value, the rest of their word or the next one, as
// --check-hash-based-pycs takes the next; -- ends the options.
//
// It is a launch only on a line whose record names python (keptPython), and
// only to the hooks (pyLaunches): the launch bit never keeps it, and verify
// reads such a call as a wrapper's only from its kept program and an output
// a runner's row signed (gateout.WrapperLaunch), so a Python file elsewhere
// on a line (`cat > t.py <<EOF ... python3 t.py`, `uv run python t.py`, one
// inside a -c line) is no launch, as before the card.
func pythonFile(c Command) bool {
	if len(c.Words) == 0 || !pythonName().MatchString(path.Base(c.Words[0])) {
		return false
	}
	args := c.Words[1:]
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return i+1 < len(args) && args[i+1] != "" && args[i+1] != "-" && (i+2 >= len(args) || !reportWords[args[i+2]])
		case a == "" || a == "-":
			return false
		case strings.HasPrefix(a, "--"):
			if reportWords[a] || strings.HasPrefix(a, "--help") {
				return false
			}
			if a == "--check-hash-based-pycs" {
				i++
			}
		case a[0] == '-':
			for k := 1; k < len(a); k++ {
				switch a[k] {
				case 'c', 'm', 'h', '?', 'V':
					return false
				case 'W', 'X':
					if k == len(a)-1 {
						i++
					}
					k = len(a)
				}
			}
		default:
			return i+1 >= len(args) || !reportWords[args[i+1]]
		}
	}
	return false
}

// keptPython reports a line whose record names a python interpreter as its
// program: keptProgram, deriveCut's own search over the same tokens, names
// one that pythonName matches. The one line on which a Python file launches
// (pythonFile). A line that holds no "python" costs no tokenize. Where named
// is true, prog is the base name of the kept program that search has already
// named: deriveCut makes it too and asks from there, so no search is made
// here and the two answers cannot differ.
func keptPython(cmd, prog string, named bool) bool {
	if !strings.Contains(cmd, "python") {
		return false
	}
	if !named {
		toks, err := tokenizeProgram(cmd)
		i, ok := keptProgram(toks, err == errUncertain || err == errTokenBound, controlByte(cmd))
		if !ok {
			return false
		}
		prog = path.Base(toks[i].text)
	}
	return pythonName().MatchString(prog)
}

// PythonProgram reports a kept program that names a python interpreter
// (pythonName), the program a line on which a Python file launched keeps
// (keptPython): gateout.WrapperLaunch reads such a call as a wrapper's where
// a runner's row signed its output.
func PythonProgram(program string) bool {
	return pythonName().MatchString(program)
}

// launch reports a command that may start a gate's run: a script named by
// its extension (wrapperProgram's rule) whose first argument is no report
// word, a shell (shellLaunch), or tox or nox run for a named target
// (targetLaunch), as the command's own program or as the one a launcher runs
// (`uv run tox -e py312`, `python3 -m nox -s tests`; unwrappedIn, the step
// the runner reader takes), and behind `timeout DURATION` and `time [-p]`,
// which hand the program's exit status on (prefixIn, the runner reader's
// reading of the same two words: rules version 29). Any other program is no
// launch: a script or a shell behind env, sudo, nohup, nice, exec or command,
// behind a timeout with an option before its duration (-k, -s,
// --preserve-status), or behind a launcher (`uv run ./t.sh`): no run is
// guessed from a program no rule names. A Python file is a launch too, but
// only where the whole line is in view (pythonFile, keptPython), so the
// walkers of a call's own line add it (launchesIn's py), and launch alone
// never does. c is a command of line, in whose set the line a shell's -c runs
// is read (listReading.of).
func launch(line *listReading, c Command, depth int) bool {
	if len(c.Words) == 0 {
		return false
	}
	i, prog, ok := prefixIn(c.word, 0, path.Base(c.Words[0]), len(c.Words))
	if !ok {
		return false
	}
	args := c.Words[i+1:]
	if at, name := unwrappedIn(c.word, i, prog, len(c.Words)); wordsForProgram(targetLaunchers, name) != nil {
		prog, args = name, c.Words[at+1:]
	}
	switch {
	case shells[prog]:
		return shellLaunch(line, args, depth)
	case strings.HasSuffix(prog, ".sh") || strings.HasSuffix(prog, ".bash"):
		return len(args) == 0 || !reportWords[args[0]]
	case wordsForProgram(targetLaunchers, prog) != nil:
		return targetLaunch(prog, args)
	}
	return false
}

// word is c's k-th word and whether the shell takes it as written: no
// expansion (Expands) and no escape in it, literalWord's reading as far as a
// Command keeps it.
func (c Command) word(k int) (string, bool) {
	return c.Words[k], !c.Expands[k] && !strings.Contains(c.Words[k], `\`)
}

// targetLaunchers are the words, by program, that name the one target a tox
// or nox line runs: tox's env (-e, --env), label (-m) and factor (-f), nox's
// session (-s, --session, -e), keyword (-k) and tag (-t), as notARun spells
// them. notARun refuses such a line as a run, since the target may be a test
// env or docs or lint; read as a launch, its output counts for a gate only
// where a test runner signed it (WRAPPER-RUN1, item 11b). A plain tox or nox
// is a runner's line and no launch.
var targetLaunchers = []programWords{
	{"tox", []string{"-e*", "--env*", "-m", "-f"}},
	{"nox", []string{"-s*", "--session*", "-e*", "-k*", "--keywords*", "-t*", "--tags*"}},
}

// prefixIn is runnerPrefix over a command's words, for the launch rule
// (launch), which reads a Command and not tokens: word(k) gives the k-th
// word's text and whether the shell takes it as written (Command.word), and
// end is the number of words. It steps past `timeout DURATION`, then `time`
// (`time -p`), each at most once and in that order, with runnerPrefix's
// refusals: an option before the duration (-k, -s, --preserve-status) refuses,
// and so does a prefix with no word after it that plainWord can name. It
// returns the index and name of the word after them, or i and prog unchanged
// where there is no prefix; ok is false where a prefix has no such word.
//
// The two readers differ only where a Command differs from its tokens, which
// keep their quotes and their redirections: `timeout "60" ./t.sh` and
// `timeout >/dev/null 60 ./t.sh` are read here and refused there, a script
// behind them launching all the same, and a bracket or a brace in a word is an
// expansion here (Command.Expands). One table of lines holds both readers
// (TestLP1_BothReadersTakeTheSamePrefix), so a change to either shows.
func prefixIn(word func(k int) (string, bool), i int, prog string, end int) (int, string, bool) {
	text := func(k int) (string, bool) {
		if k >= end {
			return "", false
		}
		return word(k)
	}
	named := func(k int) bool {
		w, plain := text(k)
		return plain && plainWord(w)
	}
	if prog == "timeout" {
		if d, plain := text(i + 1); !plain || !isDuration(d) || !named(i+2) {
			return i, prog, false
		}
		w, _ := word(i + 2)
		i, prog = i+2, path.Base(w)
	}
	if prog == "time" {
		next := i + 1
		if w, _ := text(next); w == "-p" && named(next) {
			next++
		}
		if !named(next) {
			return i, prog, false
		}
		w, _ := word(next)
		i, prog = next, path.Base(w)
	}
	return i, prog, true
}

// targetLaunch reports a tox or nox line, given its arguments, that names a
// target (targetLaunchers) and no word that lists, configures, installs only,
// executes a command of its own, or asks for help or version: the rest of
// prog's notARun entry (tox's exec and e among them), and notARunAny. A target
// word with no value in it (`-e`, `--env`) takes the next word as its value,
// which is not read, so `tox -e c` names env c and not tox's config alias.
// Words after -- are the target's own arguments and are not read.
func targetLaunch(prog string, args []string) bool {
	named := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return named
		case onList(a, wordsForProgram(targetLaunchers, prog)):
			named = true
			if !strings.Contains(a, "=") && (len(a) == 2 || strings.HasPrefix(a, "--")) {
				i++
			}
		case onList(a, notARun[prog]) || onList(a, notARunAny):
			return false
		}
	}
	return named
}

// shellLaunch reports a shell, given its arguments, that runs something: a
// script whose first argument is no report word, its standard input (no
// script, no -c: a here-document or a pipe), or a -c line that launches
// (launchesIn) or names a runner (namesRunner). A shell asked to read
// without running (-n, -o noexec) or for its help or version launches
// nothing. Its options are shellOperand's reading. The -c line is read once
// for both, in the set of line, the line the shell stands in (listReading.of).
func shellLaunch(line *listReading, args []string, depth int) bool {
	i, cline, runs := shellOperand(args)
	switch {
	case !runs:
		return false
	case i >= len(args):
		return !cline
	case cline:
		inner := line.of(args[i])
		return depth < maxLaunchDepth && (launchesIn(inner, depth+1, false) || namesRunner(inner))
	}
	return i+1 >= len(args) || !reportWords[args[i+1]]
}

// shellOperand reads a shell's arguments as the shells read their options:
// single-dash letters in one word, -o taking the next word, -- ending them.
// at is the index of the first operand, len(args) where none stands; cline
// reports a -c among the options before it; runs is false where the shell is
// asked to read without running (-n, -o noexec) or for its help or version
// (a long report word). The one reading of a shell's options, for the launch
// rule (shellLaunch) and for the line a -c runs (shellLine).
func shellOperand(args []string) (at int, cline, runs bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			return i + 1, cline, true
		case strings.HasPrefix(a, "--"):
			if reportWords[a] {
				return len(args), cline, false
			}
		case len(a) > 1 && (a[0] == '-' || a[0] == '+'):
			letters := a[1:]
			if a[0] == '-' && strings.ContainsRune(letters, 'n') {
				return len(args), cline, false
			}
			if strings.ContainsRune(letters, 'c') {
				cline = true
			}
			if strings.ContainsRune(letters, 'o') && i+1 < len(args) {
				i++
				if a[0] == '-' && args[i] == "noexec" {
					return len(args), cline, false
				}
			}
		default:
			return i, cline, true
		}
	}
	return len(args), cline, true
}

// shellPast is the index in c's words of the shell c runs, past `timeout
// DURATION` and `time [-p]` as the launch rule steps past them (prefixIn): 0
// for a shell with no prefix, and false where c names no shell there. A shell
// behind a launcher or sudo (`uv run bash -c`, `sudo sh -c`), behind a
// timeout with an option before its duration (`timeout -k 5 60 bash -c`), or
// a prefix with no word after it is none, as none of them is a launch.
//
// The one reading of which word is the shell, for the readers of a shell's -c
// line (shellLine, shellLineAfterRun). The masked parser refuses a line for a
// -c anywhere after its program (runsShellLine), so `timeout 60 bash -c
// 'pytest tests; sed -i s/a/b/ app/core.py'` reaches them, and each reads the
// shell where the launch rule does: a reader that took the first word for the
// shell would see `timeout`, read no -c line, and leave the edit after the
// run unplaced.
func shellPast(c Command) (int, bool) {
	if len(c.Words) == 0 {
		return 0, false
	}
	at, prog, ok := prefixIn(c.word, 0, path.Base(c.Words[0]), len(c.Words))
	return at, ok && shells[prog]
}

// shellLine is the line a shell command c runs by -c (card -C ORDER of
// 11-27): the first operand where a -c stands among the shell's options
// (shellOperand), as the launch rule reads it, past the shell's prefix
// (shellPast): `timeout 60 bash -c 'line'` runs line as `bash -c 'line'`
// does. depth is that of the line c stands in, 0 for a call's own. It is read
// only where the shell runs, depth is under maxLaunchDepth, and the shell
// takes the word as written (Command.word: no expansion, no escape), so its
// text is the line the shell runs. False anywhere else, and that line is not
// looked into, as no -c line was before the card. A shell behind a launcher or
// sudo (`sudo sh -c`, `uv run bash -c`) is no shell here, as it is no launch.
func shellLine(c Command, depth int) (string, bool) {
	if depth >= maxLaunchDepth {
		return "", false
	}
	at, ok := shellPast(c)
	if !ok {
		return "", false
	}
	args := c.Words[at+1:]
	first, cline, runs := shellOperand(args)
	if !cline || !runs || first >= len(args) {
		return "", false
	}
	return c.word(at + 1 + first)
}

// shellLineAt is shellLine for the command whose program is toks[prog], read
// to the end of its stage; a program that is neither a shell nor a prefix
// (timeout, time) costs no Command.
func shellLineAt(toks []token, prog, depth int) (string, bool) {
	if !shellOrPrefix(toks[prog]) {
		return "", false
	}
	e, _ := stageEnd(toks, prog)
	return shellLine(commandOf(toks, prog, e), depth)
}

// shellOrPrefix reports a program's word that is a shell's name or one of the
// prefixes a shell is read past (shellPast).
func shellOrPrefix(word token) bool {
	name := path.Base(word.text)
	if word.meta || !shells[name] && name != "timeout" && name != "time" {
		return false
	}
	return true
}

// runnerNamed reports a line one of whose commands is a runner on the runner
// lists, test, build or check (runnerLists), as statusMasked's parser marks
// them: `sh -c 'go test ./...'` runs one, which the outer line's parser does
// not look into (runsShellLine). A check runner is a gate's run as a build
// runner is: `sh -c 'golangci-lint run'` may run a lint gate. The line's
// reading is the one the launch rule read it with (shellLaunch), which asks
// namesRunner, and that keeps the answer.
func runnerNamed(line *listReading) bool {
	if controlByte(line.cmd) {
		return false
	}
	toks, err := line.tokens()
	if err != nil {
		return false
	}
	p := &lineParser{toks: toks, groups: map[string]int{}, assigned: map[string]bool{}}
	if _, ok := p.parseLine(); !ok {
		return false
	}
	return len(p.runners) > 0
}

// launchWord is launches' first step, a byte scan: a line holding no
// script's extension and no shell's, tox's or nox's name as a word launches
// nothing, and costs no tokenize. A word here is the name with no letter,
// digit, _, - or . on either side, so bash and /bin/sh are words and shasum,
// push and sh.rc are not.
func launchWord(line string) bool {
	if strings.Contains(line, ".sh") || strings.Contains(line, ".bash") {
		return true
	}
	for name := range shells {
		if holdsWord(line, name) {
			return true
		}
	}
	for _, t := range targetLaunchers {
		if holdsWord(line, t.prog) {
			return true
		}
	}
	return false
}

// holdsWord reports name in line as a word (launchWord's reading).
func holdsWord(line, name string) bool {
	for from := 0; ; {
		i := strings.Index(line[from:], name)
		if i < 0 {
			return false
		}
		i += from
		if j := i + len(name); (i == 0 || !wordByte(line[i-1])) && (j == len(line) || !wordByte(line[j])) {
			return true
		}
		from = i + 1
	}
}

// wordByte is a byte a program name may hold beside a shell's name.
func wordByte(b byte) bool {
	return b == '_' || b == '-' || b == '.' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

// RecordedLaunch is how a record reads a line's launch: its launch bit where
// the record carries one (recorded: a declaration of call schema 10 or
// later), else its first program alone (wrapperProgram), the reading every
// record before the bit had, which stands for the line's.
func RecordedLaunch(program *string, launch, recorded bool) bool {
	if recorded {
		return launch
	}
	return wrapperProgram(program)
}

// HookLaunch is how the hooks read a line's launch as it was declared or as
// it ran: Launch, or on a line whose record names python a Python file
// (PyLaunch). The record keeps Launch alone; its readers take the python
// half from the kept program and output (gateout.WrapperLaunch).
func (s Shape) HookLaunch() bool {
	return s.Launch || s.PyLaunch
}
