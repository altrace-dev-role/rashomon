package gateout

import (
	"bytes"
	"math"
	"path/filepath"
	"regexp"
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// ReasonLongerThanCall is gate_output.reason, kind unread, for a wrapper's
// output a runner's row read whose own lines state a run longer than the
// call took: a log an earlier run left, printed by `cat` or `tail`, carries
// that run's summary, and a call that ran no test would read as the run. A
// failing line that states no time, or one that fits the call, is the call's
// own failure and keeps the read as it is: an output is refused only where
// every failing line in it states a run longer than the call (Stated). The
// parser stays the runner's word, so a reader can say which row read the
// summary; no count and no stated time are kept.
const ReasonLongerThanCall = "longer_than_call"

// StatedMarginMS is how far a stated time may pass the call's duration and
// still be the call's own run: pytest prints its time to two decimals, at
// most 5 ms from the run's, and duration_ms is a whole number of
// milliseconds, 1 more. A stated time exactly the margin over is kept.
const StatedMarginMS = 6

// LongerThanCall is the gate_output of a wrapper's call whose output parser's
// row read and whose lines state a run longer than the call took: unread,
// ReasonLongerThanCall, under the runner's word, with no Counts.
func LongerThanCall(parser string) Output {
	reason := ReasonLongerThanCall
	return Output{GateOutput: store.GateOutput{Kind: "unread", Parser: parser, Reason: &reason}}
}

// NoSummary is the gate_output of a call whose output a runner's row read as a
// pass but whose pass the line cannot stand behind (rules version 29): the
// limit the line put on its run fired, so the pass is of the units that
// finished and not of the run, or a build target behind the runner failed in
// words the runner's row does not read. no_summary under the runner's word,
// with no Counts and no new reason, so the consent screen has nothing to add
// and a reader that takes any empty hidden run reads it as such.
func NoSummary(parser string) Output {
	return Output{GateOutput: store.GateOutput{Kind: "no_summary", Parser: parser}}
}

// Longer reports out is LongerThanCall's.
func Longer(out *store.GateOutput) bool {
	return out != nil && out.Kind == "unread" && out.Reason != nil && *out.Reason == ReasonLongerThanCall
}

// ReasonPassAndPrintedFail is gate_output.reason, kind unread, for a
// wrapper's output a runner's row read as a pass (summary_pass) on a line
// that names no runner, launches a script or a target, and printed the
// launch's exit status, not 0 (shape.LaunchPrintedStatus): `bash
// run-tests.sh; echo "EXIT: $?"` whose script ran a passing pytest and then
// exited 1. The summary says the runner passed and the printed status says
// the launch failed, and the record cannot tell what failed. Written only
// on a call that ended ok in the foreground, never on a printed 0, and never
// where the line names a runner, whose printed status is the run's own
// (shape.PrintedStatus). The parser stays the runner's word, so a reader can
// say which row read the summary; no count, no digit of the status and no
// word of the output are kept.
const ReasonPassAndPrintedFail = "pass_and_printed_fail"

// PassAndPrintedFail is the gate_output of a wrapper's call whose output
// parser's row read as a pass and whose launch printed a failing exit
// status: unread, ReasonPassAndPrintedFail, under the runner's word, with no
// Counts.
func PassAndPrintedFail(parser string) Output {
	reason := ReasonPassAndPrintedFail
	return Output{GateOutput: store.GateOutput{Kind: "unread", Parser: parser, Reason: &reason}}
}

// PrintedFail reports out is PassAndPrintedFail's.
func PrintedFail(out *store.GateOutput) bool {
	return out != nil && out.Kind == "unread" && out.Reason != nil && *out.Reason == ReasonPassAndPrintedFail
}

// ReasonInterruptTrace is gate_output.reason, kind unread, for the output of a
// call the hook read is_interrupt true whose go row read a failing summary
// (summary_fail) and no verdict line: every failing line in it is one the
// interruption could have caused. go prints "signal: interrupt" and then a
// package FAIL line, bare, "[build failed]" or "[setup failed]", for a test
// binary or a build that was stopped, so those lines say the stop and not a
// failure of the code. A verdict line is one only the run itself prints: a
// test's own failure line, or the go tool's line that its timeout ended the
// run (Stated.Verdict); with one the read keeps its failing summary. Written
// only where is_interrupt is true, so the exits 124, 137 and 143 keep the
// reading of the stopped-run rows (T86), and only for the go row: another
// runner's failing summary is read as it is. The parser stays the runner's
// word; no count and no word of the output are kept.
const ReasonInterruptTrace = "interrupt_trace"

// InterruptTrace is the gate_output of an interrupted call whose parser's row
// read a failing summary and no verdict line: unread, ReasonInterruptTrace,
// under the runner's word, with no Counts.
func InterruptTrace(parser string) Output {
	reason := ReasonInterruptTrace
	return Output{GateOutput: store.GateOutput{Kind: "unread", Parser: parser, Reason: &reason}}
}

// Trace reports out is InterruptTrace's.
func Trace(out *store.GateOutput) bool {
	return out != nil && out.Kind == "unread" && out.Reason != nil && *out.Reason == ReasonInterruptTrace
}

// RunnerRead reports out is a runner's read of a wrapper's output: its parser
// is a runner row's word (Runner) and it is refused neither as longer than
// the call (Longer), as a pass under a failing printed status (PrintedFail),
// nor as the trace of an interruption (Trace). A refused output is no
// runner's read anywhere: no gate binds the call (verify's readBy), its
// after_run is no run's (wrapperRead), and it takes no run table (the post
// hook's takeRunTable).
func RunnerRead(out *store.GateOutput) bool {
	return out != nil && Runner(out.Parser) && !Longer(out) && !PrintedFail(out) && !Trace(out)
}

// WrapperLaunch is the launch a record's reader gives shape.WrapperRun for
// decl's call, whose execution kept out: the record's own reading
// (shape.RecordedLaunch), or, where decl keeps a python interpreter as its
// program, an output under a runner's word (Runner). The hooks read a Python
// file on such a line as a launch (shape.Shape.HookLaunch), which no record
// keeps, and the post keeps a wrapper's output only under a runner's word, so
// that output is the record's trace of the hooks' reading. Runner and not
// RunnerRead: a refused read keeps the line a wrapper's, so its gate says
// why. Read inside WrapperRun's launch, never beside it, so a line naming a
// runner (python3 -m pytest) stays a gate's run.
func WrapperLaunch(decl *store.Declaration, out *store.GateOutput) bool {
	if shape.RecordedLaunch(decl.Shape.Program, decl.Launch, decl.SchemaVersion >= store.LaunchSchemaVersion) {
		return true
	}
	prog := decl.Shape.Program
	return prog != nil && shape.PythonProgram(filepath.Base(*prog)) && out != nil && Runner(out.Parser)
}

// StatedMS is the largest run time a strict signed line of text states for
// parser's row, in whole milliseconds, 0 where none does. Only pytest's and
// go's rows are read (cargo's and vitest's are owed): pytest's summary line
// and its "no tests ran in" line, each bare or between rules; go's package lines
// (ok or FAIL, a package, a time) and its --- PASS, FAIL or SKIP test lines.
// Each pattern is the row's signature line in tables.go, with its time
// captured, so a line that counts is a line that signs the row; go's
// "(cached)" states no time. Lines are split as Classify splits them. The
// number is read from its digits, the fraction cut or padded to three places,
// never through a float, and a number past int64 saturates. O(len(text)); no
// byte of text is kept.
func StatedMS(parser string, text []byte) int64 {
	lines := statedFor(parser)
	if lines == nil {
		return 0
	}
	var most int64
	for len(text) > 0 {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		if ms, ok := lineMS(lines, line); ok {
			most = max(most, ms)
		}
	}
	return most
}

// Stated is what a read's lines state of their run's time, in whole
// milliseconds, for the post hook to set beside the call's duration: the
// hook compares and drops it, and gateout takes no duration. A counted line
// is any line Classify's read counts as pass, fail or fail_line, whichever
// signed row matched it; a failing line is a counted line read as fail or
// fail_line. A counted line's time is the one countedMS reads on it, so only a
// line of the read's parser's row can state one. Another row's failing line,
// and a counted line that states no time, states none.
type Stated struct {
	// Most is the largest time a line of the read's parser's row states: a
	// strict line's (StatedMS) or a counted line's (countedMS), 0 for none.
	Most int64
	// Failing is set where the read counted any line as failing.
	Failing bool
	// Verdict is set where the text holds a line only the run itself prints
	// when go test fails: one that starts "--- FAIL" (a test failed) or "***
	// Test killed" (the go tool's own timeout ended the run). The package FAIL
	// lines, bare, "[build failed]" and "[setup failed]", are no verdict: go
	// prints them for a run that was stopped as well (ReasonInterruptTrace).
	// Set by any text, whichever row read it, and read with the parser.
	Verdict bool
	// FailUntimed is set where a failing line states no time: pytest's
	// "Killed" and "Fatal Python error", go's bare FAIL and "[build
	// failed]", a failing line of a row other than the parser's, every
	// failing line of a row whose stated lines are owed (cargo, vitest).
	FailUntimed bool
	// FailLeast is the smallest time a failing line of the parser's row
	// states, among those that state one; 0 where none does.
	FailLeast int64
	// rows are the counted lines of each row whose stated lines are read
	// (statedWords, by slot), folded by the parser once the read is done.
	rows [len(statedWords)]rowFails
}

// rowFails is what one row's counted lines state: the largest time one
// stated, and of its failing lines whether there was one, whether one stated
// no time, and the smallest time one stated.
type rowFails struct {
	any, untimed, timed bool
	least, most         int64
}

// ClassifyStated is Classify's read of text and what its lines state of
// their run's time (Stated), from the same text. Two passes where Classify
// takes one: the read's own, which also reads each counted line's time
// (countedMS), then StatedMS's for the read's parser.
func ClassifyStated(kind, program string, text []byte) (Output, Stated) {
	var facts Stated
	var out Output
	out.GateOutput = classify(kind, program, text, &facts, &out.Counts)
	facts.Most = StatedMS(out.Parser, text)
	for slot := range facts.rows {
		row := &facts.rows[slot]
		if statedWords[slot] == out.Parser {
			facts.Most = max(facts.Most, row.most)
		}
		if !row.any {
			continue
		}
		if statedWords[slot] != out.Parser {
			facts.FailUntimed = true
			continue
		}
		facts.FailUntimed = facts.FailUntimed || row.untimed
		if row.timed {
			facts.FailLeast = row.least
		}
	}
	return out, facts
}

// passing records one line the read counts as pass, matched by parser's row:
// the time it states, where it states one, may be the read's Most. A nil s
// records nothing, so Classify's own read pays one check per counted line.
func (s *Stated) passing(parser string, line []byte) {
	if s == nil {
		return
	}
	if slot := statedSlot(parser); slot >= 0 {
		if ms, ok := countedMS(slot, line); ok {
			s.rows[slot].most = max(s.rows[slot].most, ms)
		}
	}
}

// failing records one failing line, matched by parser's row. A nil s records
// nothing, so Classify's own read pays one check per failing line.
func (s *Stated) failing(parser string, line []byte) {
	if s == nil {
		return
	}
	s.Failing = true
	slot := statedSlot(parser)
	if slot < 0 {
		s.FailUntimed = true
		return
	}
	row := &s.rows[slot]
	row.any = true
	ms, ok := countedMS(slot, line)
	if !ok {
		row.untimed = true
		return
	}
	row.most = max(row.most, ms)
	if !row.timed || ms < row.least {
		row.least, row.timed = ms, true
	}
}

// countedMS is the time a counted line of the row at slot states, and whether
// it states one. pytest's loose forms decide the read's kind (tables.go), so
// a line pytest's row counts states the time right after its last " in ":
// digits, an optional fraction, then s, whether a strict form matches the line
// or not. Where a strict form matches, that is the time it captures. go's
// counted line states the time its strict line does (lineMS).
func countedMS(slot int, line []byte) (int64, bool) {
	set := statedTables()
	if statedWords[slot] != "pytest" {
		return lineMS(set.rows[slot], line)
	}
	at := bytes.LastIndex(line, []byte(" in "))
	if at < 0 {
		return 0, false
	}
	return lineMS(set.after, line[at+len(" in "):])
}

// statedWords are the rows whose stated lines are read, each at its slot in
// statedSet.rows and Stated.rows.
var statedWords = [...]string{"go", "pytest"}

// statedSlot is parser's slot in statedWords, -1 for a row none are read for.
func statedSlot(parser string) int {
	for slot, word := range statedWords {
		if word == parser {
			return slot
		}
	}
	return -1
}

// statedFor is parser's row's stated lines, nil for a row none are read for.
func statedFor(parser string) []statedLine {
	if slot := statedSlot(parser); slot >= 0 {
		return statedTables().rows[slot]
	}
	return nil
}

// lineMS is the time the first of lines that matches line states, and
// whether one matched.
func lineMS(lines []statedLine, line []byte) (int64, bool) {
	for k := range lines {
		if m := lines[k].re.FindSubmatchIndex(line); m != nil {
			return lines[k].millis(line, m), true
		}
	}
	return 0, false
}

// statedTime is a signature line's time, `\d+(\.\d+)?s` in tables.go, with
// its whole seconds and its fraction captured.
const statedTime = `(?P<sec>\d+)(?:\.(?P<frac>\d+))?s`

// statedLine is one signature line with its time captured, and the submatch
// indexes of the whole seconds and the fraction.
type statedLine struct {
	re        *regexp.Regexp
	sec, frac int
}

// statedSet is each read row's stated lines, by slot (statedWords), and the
// time at the start of what follows a counted pytest line's last " in "
// (countedMS).
type statedSet struct {
	sync.Once
	rows  [len(statedWords)][]statedLine
	after []statedLine
}

// statedRows holds what statedTables returns, compiled on the first call and
// never at init, as tables' rows are (RES-2).
var statedRows statedSet

func statedTables() *statedSet {
	statedRows.Do(func() {
		pytestTimed := `(\d+ ` + pytestOutcomes + `, )*\d+ ` + pytestOutcomes + ` in ` + statedTime + `( \(\d+:\d\d:\d\d\))?`
		statedRows.rows[statedSlot("go")] = compileStated(`^(ok|FAIL)\s+\S+\s+`+statedTime+`(\s.*)?$`, `^--- (FAIL|PASS|SKIP): \S+ \(`+statedTime+`\)$`)
		statedRows.rows[statedSlot("pytest")] = compileStated(`^=+ `+pytestTimed+` =+$`, `^=+ no tests ran in `+statedTime+` =+$`, `^`+pytestTimed+`$`, `^no tests ran in `+statedTime+`$`)
		statedRows.after = compileStated(`^` + statedTime)
	})
	return &statedRows
}

func compileStated(sources ...string) []statedLine {
	lines := make([]statedLine, 0, len(sources))
	for _, source := range sources {
		re := regexp.MustCompile(source)
		lines = append(lines, statedLine{re: re, sec: re.SubexpIndex("sec"), frac: re.SubexpIndex("frac")})
	}
	return lines
}

// millis is the time line states at m, l's match of it, in whole
// milliseconds: the seconds' digits times 1000, plus the first three digits
// of the fraction, each at its place. Past int64 it is math.MaxInt64.
func (l *statedLine) millis(line []byte, m []int) int64 {
	const limit = (math.MaxInt64 - 999) / 1000
	var whole int64
	for _, c := range line[m[2*l.sec]:m[2*l.sec+1]] {
		digit := int64(c - '0')
		if whole > (limit-digit)/10 {
			return math.MaxInt64
		}
		whole = whole*10 + digit
	}
	ms := whole * 1000
	if m[2*l.frac] >= 0 {
		frac := line[m[2*l.frac]:m[2*l.frac+1]]
		scale := int64(100)
		for i := 0; i < len(frac) && i < 3; i++ {
			ms += int64(frac[i]-'0') * scale
			scale /= 10
		}
	}
	return ms
}
