package shape

import (
	"slices"
	"strings"
	"sync"
)

// The runner's name and the stage that hid its status (D229). Both are words
// the binary ships and never a word of the line: RunnerName is a row of
// testCommands or buildCommands, read back by the row's index; MaskedBy is
// one of stageNames, chosen by comparing the stage's program and flags with
// fixed words, which are then dropped. A line whose runner no row names, and a
// stage no list names, give "other" or nothing -- never the line's own text.

// testCommandNames and buildCommandNames are the rows of the runner lists
// written out as one string each, in the lists' order, built once from them so
// that a row added to a list is named with it (TestMO1_RowNamesAreTheRows). A
// runnerGroup holds a pointer to its entry: two lines that run the same row
// carry the same string. They are built on first use, not at package init:
// every hook call would allocate them there, and RES-2 bounds init at 64 KiB.
var (
	testCommandNames  = sync.OnceValue(func() []string { return rowNames(testCommands) })
	buildCommandNames = sync.OnceValue(func() []string { return rowNames(buildCommands) })

	lintCommandNames      = sync.OnceValue(func() []string { return rowNames(lintCommands) })
	typecheckCommandNames = sync.OnceValue(func() []string { return rowNames(typecheckCommands) })
	scanCommandNames      = sync.OnceValue(func() []string { return rowNames(scanCommands) })
)

func rowNames(rows [][]string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = strings.Join(r, " ")
	}
	return out
}

// The stages of a pipe, by index into stageNames. stageOther is zero, so a
// command no stage read sets is "other".
const (
	stageOther = iota
	stageTail
	stageTee
	stageCat
	stageHead
	stageGrep
	stageWC
	stageSort
	stageCut
)

var stageNames = [...]string{"other", "tail", "tee", "cat", "head", "grep", "wc", "sort", "cut"}

// MaskedByIDMax is the largest id MaskedByID returns. verify keeps a bit of
// its own above it in the byte that holds the id (gateRun.MaskedByBits), and
// a constant there stops the build if the words ever reach that bit.
const MaskedByIDMax = len(stageNames)

// OutputOutcomeRulesVersion is the first RulesVersion at which masked_by is
// decided, so that a masked run's outcome may be read from its output's summary
// (D229). A record written under an earlier version holds no such word, and a
// reader that takes an outcome from the output asks this of it first.
const OutputOutcomeRulesVersion = 11

// PerUnitTailRulesVersion is the first RulesVersion at which a `tail` that
// hid a per-unit runner's status (go test, cargo test: gateout.PerUnit) no
// longer lets an empty_run in its output decide the run. The window holds the
// last package's or target's lines, not the run's, so "no test files" in it
// is one unit's. A reader that takes an outcome from the output asks this of
// the record first, and a record written under an earlier version reads as it
// did.
const PerUnitTailRulesVersion = 25

// NoTestExitRulesVersion is the first RulesVersion at which an empty_run in a
// run's output no longer decides a run whose exit failed by a status other
// than the runner's own for a run that ran no test (gateout.NoTestExit):
// pytest's 5 is that run, and a usage error (4), an interrupt (2) or a crash
// (1) beside the same output is a failure with nothing to say it ran no test.
// A reader that takes an outcome from the output asks this of the record
// first, and a record written under an earlier version reads as it did.
const NoTestExitRulesVersion = 25

// VerdictFlagsRulesVersion is the first RulesVersion at which a test runner's
// words, which runner_digest digests and its runs are grouped by, leave out
// the flags that change no verdict (verdictFlags): `pytest -q` and `pytest`
// are one runner's words, as `make test 2>&1 | tail` and `make test` already
// were. A record written under an earlier version digested every word, so a
// reader that compares a gate's words with a run's asks this of the run first
// and reads such a record by the words as written (DeriveWritten), as it did.
const VerdictFlagsRulesVersion = 28

// RunnerNames is the vocabulary of runner_name: the words of every row of the
// runner lists, in the order runnerLists reads them, for the store check that holds a record's runner_name to
// the binary's own words.
func RunnerNames() []string {
	var out []string
	for _, l := range runnerLists {
		out = append(out, l.names()...)
	}
	return out
}

// The ids below are for a reader that holds a run in memory for every call of
// a turn (verify's gateRun): a word it would hold as a string costs sixteen
// bytes in every run, masked or not, where its place in the list is one byte
// beside the flags the run already has (D209, D173d). Id 0 is no word.
var runnerIDs struct {
	once sync.Once
	m    map[string]uint8
}

// RunnerNameID is the place of a runner_name among RunnerNames, counted from
// 1: 0 for a word that is none, such as an empty one or one a record was
// tampered to hold. RunnerNameOf reads it back.
func RunnerNameID(name string) uint8 {
	runnerIDs.once.Do(func() {
		names := RunnerNames()
		runnerIDs.m = make(map[string]uint8, len(names))
		for i := len(names) - 1; i >= 0 && i < 255; i-- {
			runnerIDs.m[names[i]] = uint8(i + 1)
		}
	})
	return runnerIDs.m[name]
}

// RunnerNameOf is the runner_name an id from RunnerNameID stands for, "" for
// 0 or an id past the lists. The string is the binary's own.
func RunnerNameOf(id uint8) string {
	i := int(id) - 1
	if i < 0 {
		return ""
	}
	for _, l := range runnerLists {
		if n := l.names(); i < len(n) {
			return n[i]
		}
		i -= len(l.names())
	}
	return ""
}

// RunnerKey is the key a gate matched at its runner (match:default) and a run
// meet at, the one function both sides call (card GATE-BIND1, R47-R49): the
// runner's row name where the row names the work, so no argument enters it
// (`go test -count=1 ./...` is "go test"), else digest, the keyed digest of
// the runner's exact words, for a launcher row (launcherRows) and for a run
// recorded before call schema 8, which names no runner. name is RunnerName,
// "" for none; digest is RunnerDigest; ok is false where there is no runner.
// The two forms never collide: a digest is hex, a name key starts with a NUL.
// RunnerDigest itself keeps the words: it is the learned families' key, and
// `go test ./a` red then `go test ./b` green must stay two families (D-e).
// From VerdictFlagsRulesVersion it leaves out only a flag that changes no
// verdict (verdictFlags); no word that says which tests run is ever listed,
// so D-e holds: ./a and ./b stay two families, and `-run X` stays a word.
// Two rows that run the same work meet at one name (sameWork): a gate read
// as `pytest` binds `python3 -m pytest tests/x.py` (INFER-FALSE1, B302).
func RunnerKey(name string, digest *string) (key string, ok bool) {
	switch {
	case digest == nil:
		return "", false
	case name != "" && !slices.Contains(launcherRows, name):
		for _, w := range sameWork {
			if w[0] == name {
				name = w[1]
			}
		}
		return "\x00" + name, true
	}
	return *digest, true
}

// sameWork pairs a test row with the row that runs the same tool on the same
// tests and passes its exit status through: the interpreter's -m form, a
// launcher's run or exec form, a project's own wrapper, npm's alias, and the
// run form of a package's test script. The left is never a right, so one pass
// maps every row (TestIF1_SameWorkIsRows). `bun run test` is no pair of `bun
// test`: one runs the script, the other bun's own runner.
var sameWork = [][2]string{
	{"python -m pytest", "pytest"}, {"python3 -m pytest", "pytest"},
	{"uv run pytest", "pytest"}, {"poetry run pytest", "pytest"},
	{"python -m unittest", "python3 -m unittest"},
	{"npx jest", "jest"}, {"npx vitest", "vitest"}, {"bundle exec rspec", "rspec"},
	{"npm t", "npm test"}, {"npm run test", "npm test"}, {"yarn run test", "yarn test"}, {"pnpm run test", "pnpm test"},
	{"mvnw test", "mvn test"}, {"gradlew test", "gradle test"},
}

// SameWorkRows is every other row sameWork puts on name's work, in the list's
// order: for "python3 -m pytest", pytest, python -m pytest, uv run pytest and
// poetry run pytest; for "pytest" the four left of it; none for a row no pair
// names (go test). The inferred gate reads them, with its own arguments, as
// its own words (declared.go's sameWords, F-614-3 (b)).
func SameWorkRows(name string) []string {
	to := name
	for _, w := range sameWork {
		if w[0] == name {
			to = w[1]
		}
	}
	var out []string
	if to != name {
		out = append(out, to)
	}
	for _, w := range sameWork {
		if w[1] == to && w[0] != name {
			out = append(out, w[0])
		}
	}
	return out
}

// MaskedByID is the place of a masked_by word among MaskedByWords, counted
// from 1: 0 for a word that is none. MaskedByOf reads it back.
func MaskedByID(word string) uint8 {
	for i, w := range stageNames {
		if w == word {
			return uint8(i + 1)
		}
	}
	return 0
}

// MaskedByOf is the masked_by word an id from MaskedByID stands for, "" for 0
// or an id past the words. The string is the binary's own.
func MaskedByOf(id uint8) string {
	if i := int(id) - 1; i >= 0 && i < len(stageNames) {
		return stageNames[i]
	}
	return ""
}

// MaskedByWords is the vocabulary of masked_by, for the schema enum test.
func MaskedByWords() []string {
	return append([]string(nil), stageNames[:]...)
}

// MaskedByKeeps reports whether the stage a masked_by word names keeps the
// runner's summary line in what the hook reads: `tail` without -c or --bytes,
// `tee` and a bare `cat` pass the whole of the output on, or the end of it,
// where a summary is. Every other word, and a word that is not one, drops it.
// The reader that takes an outcome from the output asks this and nothing else
// of the word.
func MaskedByKeeps(word string) bool {
	return word == stageNames[stageTail] || word == stageNames[stageTee] || word == stageNames[stageCat]
}

// keepsSummary reports a stage index that passes the summary on.
func keepsSummary(stage int) bool {
	return stage == stageTail || stage == stageTee || stage == stageCat
}

// stageOf says which stage the command is, whose program is the token at i,
// named prog, and whose argument words are the tokens args. The words are
// compared with fixed lists and dropped.
//
//   - tail keeps the end of the output, where a summary is, unless it counts
//     bytes (-c, --bytes, or a short cluster holding c: it may cut a line in
//     two) or reads a file named on its line, which is not the pipe; its -n
//     count is passed over.
//   - tee writes its input to its output whole, whatever files it names.
//   - cat keeps the output only with no operand: a flag may number or squeeze
//     it, and a file named is read in its place. A lone - is its input.
//   - head, grep, wc, sort and cut drop it, each by its own name.
//   - a program no list names, a quoted program, and a word the shell expands
//     are "other", which drops: an under-claim, never a read of the line.
func stageOf(toks []token, i int, prog string, args []int) int {
	if toks[i].quotedAt >= 0 || toks[i].opaque {
		return stageOther
	}
	switch prog {
	case "tail":
		return tailStage(toks, args)
	case "tee":
		return stageTee
	case "cat":
		for _, j := range args {
			if !literalWord(toks, j) || toks[j].text != "-" {
				return stageOther
			}
		}
		return stageCat
	case "head":
		return stageHead
	case "grep":
		return stageGrep
	case "wc":
		return stageWC
	case "sort":
		return stageSort
	case "cut":
		return stageCut
	}
	return stageOther
}

// tailStage is stageTail for a tail that reads the pipe's lines and stageOther
// for any other. Its arguments are read as tail reads them: `-n N`, `-nN`,
// `-N`, `+N`, `-q` and the like are counts and flags; `-c`, `--bytes` and
// their clusters count bytes; a word that is not a flag and not the count
// after a bare -n is a file, which tail reads in place of its input.
func tailStage(toks []token, args []int) int {
	countNext := false
	for _, j := range args {
		if countNext {
			// The count: a number, or a word the shell expands to one; it is
			// not a file either way.
			countNext = false
			continue
		}
		if !literalWord(toks, j) {
			return stageOther
		}
		w := toks[j].text
		switch {
		case w == "--lines" || w == "-n":
			countNext = true
		case strings.HasPrefix(w, "--"):
			// --lines=N and --quiet are not byte counts; --bytes and a long
			// option this does not list are not read.
			if !strings.HasPrefix(w, "--lines=") && w != "--quiet" && w != "--silent" {
				return stageOther
			}
		case len(w) > 1 && w[0] == '-':
			// A short cluster: any c counts bytes. A cluster that ends in n
			// takes the next word as its count (-qn 5).
			if strings.ContainsRune(w, 'c') {
				return stageOther
			}
			countNext = strings.HasSuffix(w, "n") && !allDigitsAfterDash(w)
		case len(w) > 1 && w[0] == '+' && allDigits(w[1:]):
			// The old `tail +N`, from line N.
		default:
			return stageOther
		}
	}
	if countNext {
		return stageOther
	}
	return stageTail
}

// allDigitsAfterDash reports w as - and then digits only, `-20`.
func allDigitsAfterDash(w string) bool {
	return len(w) > 1 && w[0] == '-' && allDigits(w[1:])
}

// maskedBy is the word of the stage that hid runner group g's status, which
// is one of stageNames, or nil where g is hidden by no pipe. It is read from
// the stages after the runner's in every pipeline of the line that holds the
// runner before its last stage: the first stage that drops the summary, else
// the first that keeps it. The pointer is to the binary's own word.
func (p *lineParser) maskedBy(l list, g int) *string {
	var drop, keep *string
	p.stagesAfter(l, g, &drop, &keep)
	if drop != nil {
		return drop
	}
	return keep
}

// stagesAfter reads the stages after g's in each pipeline of l, and inside
// each stage. The first stage of a pipeline that holds g is the one whose
// followers are read: a later one's are among them, so they name nothing new.
func (p *lineParser) stagesAfter(l list, g int, drop, keep **string) {
	for _, it := range l.items {
		for _, pl := range it.ao.pipes {
			read := false
			for n, c := range pl.stages {
				if !read && n < len(pl.stages)-1 && p.holds(c, g) {
					read = true
					p.followers(pl.stages[n+1:], drop, keep)
				}
				p.stagesIn(c, g, drop, keep)
			}
		}
	}
}

// followers sets drop to the word of the first of stages that drops the
// summary and keep to that of the first that keeps it, each where it is not
// set yet.
func (p *lineParser) followers(stages []command, drop, keep **string) {
	for _, after := range stages {
		stage := p.stageWord(after)
		switch {
		case !keepsSummary(stage):
			if *drop == nil {
				*drop = &stageNames[stage]
			}
		case *keep == nil:
			*keep = &stageNames[stage]
		}
	}
}

// stagesIn looks inside a compound command for pipelines of its own.
func (p *lineParser) stagesIn(c command, g int, drop, keep **string) {
	switch c := c.(type) {
	case *subshell:
		p.stagesAfter(c.body, g, drop, keep)
	case *group:
		p.stagesAfter(c.body, g, drop, keep)
	case *ifCmd:
		for k := range c.conds {
			p.stagesAfter(c.conds[k], g, drop, keep)
			p.stagesAfter(c.bodies[k], g, drop, keep)
		}
		if c.els != nil {
			p.stagesAfter(*c.els, g, drop, keep)
		}
	}
}

// stageWord is the stage a pipeline's command is: its own for a simple
// command, "other" for any compound one.
func (p *lineParser) stageWord(c command) int {
	if s, ok := c.(*simple); ok {
		return s.stage
	}
	return stageOther
}

// holds reports whether command c runs runner group g anywhere inside it.
func (p *lineParser) holds(c command, g int) bool {
	switch c := c.(type) {
	case *simple:
		return c.op == opRunner && c.runner == g
	case *subshell:
		return p.listHolds(c.body, g)
	case *group:
		return p.listHolds(c.body, g)
	case *ifCmd:
		for k := range c.conds {
			if p.listHolds(c.conds[k], g) || p.listHolds(c.bodies[k], g) {
				return true
			}
		}
		return c.els != nil && p.listHolds(*c.els, g)
	}
	return false
}

func (p *lineParser) listHolds(l list, g int) bool {
	for _, it := range l.items {
		for _, pl := range it.ao.pipes {
			for _, c := range pl.stages {
				if p.holds(c, g) {
					return true
				}
			}
		}
	}
	return false
}
