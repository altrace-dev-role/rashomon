package gateout

import (
	"bytes"
	"math"
	"path/filepath"
	"regexp"
	"sync"
	"time"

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
// parser's row, in whole milliseconds, 0 where none does. The rows read are
// statedWords': pytest's summary line and its "no tests ran in" line, each bare
// or between rules; go's package lines (ok or FAIL, a package, a time) and its
// --- PASS, FAIL or SKIP test lines; and of each other row the one line that
// ends its run (statedSources). go's and pytest's patterns are their rows'
// signature lines in tables.go, with the time captured, so a line that counts
// is a line that signs the row; go's "(cached)" states no time. Lines are split
// as Classify splits them, a CRLF output's carriage return cut off each
// (trimCR), so a run states the same time however its lines end. The number
// is read from its digits, the fraction cut or padded to three places, never
// through a float, and a number past int64 saturates. O(len(text)); no byte
// of text is kept.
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
		if ms, ok := lineMS(lines, trimCR(line)); ok {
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
	// failed]", a failing line of a row other than the parser's, and every
	// failing line of a row whose time stands on a line of its own (all of
	// statedWords' but go, pytest, cargo and swift, pest's JSON line and
	// gradle's own "BUILD FAILED in"): such an output is never refused,
	// whatever its time line says.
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
	return ClassifyStatedWithin(kind, program, text, time.Time{}, nil)
}

// ClassifyStatedWithin is ClassifyStated held to the caller's time, as
// ClassifyWithin holds Classify: the post hook's read, which asks for the
// facts of every wrapper's and delegate's output, the reads whose every line
// goes to every row. An output still being read after deadline is unread,
// budget, with no facts: none is of a read that was not kept. StatedMS's pass,
// one row's patterns over the text, is asked for only once the read is kept,
// and the clock is asked again after it. A nil now holds the read to no time.
func ClassifyStatedWithin(kind, program string, text []byte, deadline time.Time, now func() time.Time) (Output, Stated) {
	var facts Stated
	var out Output
	b := within(deadline, now)
	out.GateOutput = classifyWithin(kind, program, text, &facts, &out.Counts, b)
	if b != nil && b.spent {
		return Output{GateOutput: unreadBudget()}, Stated{}
	}
	facts.Most = StatedMS(out.Parser, text)
	if b.late() {
		return Output{GateOutput: unreadBudget()}, Stated{}
	}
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
	row := statedTables(slot)
	if statedWords[slot] != "pytest" {
		return lineMS(row.lines, line)
	}
	at := bytes.LastIndex(line, []byte(" in "))
	if at < 0 {
		return 0, false
	}
	return lineMS(row.after, line[at+len(" in "):])
}

// statedWords are the rows whose stated lines are read, each at its slot in
// statedRows, statedSources and Stated.rows.
var statedWords = [...]string{"go", "pytest", "cargo", "unittest", "ctest", "pest", "jest", "vitest", "node", "swift", "bun", "gradle", "mvn"}

// statedSources are the lines that state a run's time, for the slots past the
// first two (statedTables): what each runner prints once, when the run ends.
// cargo prints one for each target, swift test one for each suite. All are
// recorded (testdata) but two, which are from memory: jest's, "Time:
// 1.2 s, estimated 3 s", in ms under a second, and bun's, which signs its row
// ("[15.00ms]", "[1.20s]"). Of gradle's, the hours and minutes ("1h 2m 3s")
// are from memory too. A row that prints its time in more than one form has
// the others in statedMore. Two runners print other times on the
// same line, and only the run's own is read: vitest's phases, in parentheses,
// may add up to more than the run, and swift's second number is its first with
// the printer's own time.
var statedSources = [len(statedWords)]string{
	2:  `^test result: (?:ok|FAILED)\. \d+ passed; .*; finished in ` + statedTime + `$`,
	3:  `^Ran \d+ tests? in ` + statedTime + `$`,
	4:  `^Total Test time \(real\) = +` + statedNumber + ` sec$`,
	5:  `^  ` + pestInk + `Duration:` + pestInk + ` +` + pestInk + statedTimeOrMS + pestInk + `$`,
	6:  `^Time:\s+` + statedNumber + ` ?(?:(?P<milli>ms)|s)(?:, estimated .*)?$`,
	7:  `^\s*Duration\s+` + statedTimeOrMS + `(?:\s+\(.*\))?$`,
	8:  `^[#\x{2139}] duration_ms ` + statedNumber + `(?P<milli>)$`,
	9:  `^\t Executed \d+ tests?, with (?:\d+ tests? skipped and )?\d+ failures? \(\d+ unexpected\) in ` + statedNumber + ` \([\d.]+\) seconds$`,
	10: `^Ran \d+ tests? across \d+ files?\. \[` + statedTimeOrMS + `\]$`,
	11: `^BUILD (?:SUCCESSFUL|FAILED) in (?:(?P<hour>\d+)h )?(?:(?P<min>\d+)m )?` + statedTimeOrMS + `$`,
	12: mavenTotal + `(?:(?P<min>\d+):)?` + statedNumber + ` ?(?:(?P<milli>ms)|s)` + mavenClock,
}

// statedMore are the other forms a row's time line has, by slot. pest's is
// laravel/pao's JSON line (pest.go), whose keys come in one order. Maven's are
// the minutes and seconds of a run over a minute ("01:05 min") and the hours
// and minutes of one over an hour ("01:02 h"), from memory: its seconds alone
// are recorded.
var statedMore = [len(statedWords)][]string{
	5: {paoTool + `"(?:passed|failed)","tests":\d+,"passed":\d+,"assertions":\d+,"duration_ms":\s*` + statedNumber + `(?P<milli>)[,}]`},
	12: {
		mavenTotal + `(?P<min>\d+):` + statedNumber + ` min` + mavenClock,
		mavenTotal + `(?P<hour>\d+):(?P<min>\d+) h(?P<sec>)(?P<frac>)` + mavenClock,
	},
}

// mavenTotal opens Maven's time line and mavenClock ends it: a parallel build
// says its time is the wall clock's.
const (
	mavenTotal = `^\[INFO\] Total time:\s+`
	mavenClock = `(?: \(Wall Clock\))?$`
)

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
		return statedTables(slot).lines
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

// A stated time's whole number and fraction are captured (statedNumber). It is
// in seconds, `\d+(\.\d+)?s` in tables.go (statedTime), or in milliseconds
// where the group milli took part in the match, empty or not (statedTimeOrMS).
const (
	statedNumber   = `(?P<sec>\d+)(?:\.(?P<frac>\d+))?`
	statedTime     = statedNumber + `s`
	statedTimeOrMS = statedNumber + `(?:(?P<milli>ms)|s)`
)

// statedLine is one signature line with its time captured, and the submatch
// indexes of the whole number, the fraction, the millisecond mark, the minutes
// and the hours, the last three -1 where the line has none.
type statedLine struct {
	re                          *regexp.Regexp
	sec, frac, milli, min, hour int
}

// statedRow is one row's stated lines, and for pytest's the time at the start
// of what follows a counted line's last " in " (countedMS).
type statedRow struct {
	sync.Once
	lines, after []statedLine
}

// statedRows holds what statedTables returns, by slot (statedWords). A row is
// compiled when it is first asked for, never at init, as tables' rows are
// (RES-2), and never for another runner's output: each hook is a process of its
// own, so what it compiles it compiles on every call.
var statedRows [len(statedWords)]statedRow

func statedTables(slot int) *statedRow {
	row := &statedRows[slot]
	row.Do(func() {
		switch slot {
		case statedSlot("go"):
			row.lines = compileStated(`^(ok|FAIL)\s+\S+\s+`+statedTime+`(\s.*)?$`, `^--- (FAIL|PASS|SKIP): \S+ \(`+statedTime+`\)$`)
		case statedSlot("pytest"):
			pytestTimed := `(\d+ ` + pytestOutcomes + `, )*\d+ ` + pytestOutcomes + ` in ` + statedTime + `( \(\d+:\d\d:\d\d\))?`
			row.lines = compileStated(`^=+ `+pytestTimed+` =+$`, `^=+ no tests ran in `+statedTime+` =+$`, `^`+pytestTimed+`$`, `^no tests ran in `+statedTime+`$`)
			row.after = compileStated(`^` + statedTime)
		default:
			row.lines = compileStated(append([]string{statedSources[slot]}, statedMore[slot]...)...)
		}
	})
	return row
}

func compileStated(sources ...string) []statedLine {
	lines := make([]statedLine, 0, len(sources))
	for _, source := range sources {
		re := regexp.MustCompile(source)
		lines = append(lines, statedLine{re: re, sec: re.SubexpIndex("sec"), frac: re.SubexpIndex("frac"), milli: re.SubexpIndex("milli"),
			min: re.SubexpIndex("min"), hour: re.SubexpIndex("hour")})
	}
	return lines
}

// statedLimit is the most whole seconds millis turns into milliseconds.
const statedLimit = (math.MaxInt64 - 999) / 1000

// digitsAt is the number line's submatch group holds, 0 for a group the line's
// form has not or that took no part in the match, and false past statedLimit.
func digitsAt(line []byte, m []int, group int) (n int64, ok bool) {
	if group < 0 || m[2*group] < 0 {
		return 0, true
	}
	for _, c := range line[m[2*group]:m[2*group+1]] {
		digit := int64(c - '0')
		if n > (statedLimit-digit)/10 {
			return 0, false
		}
		n = n*10 + digit
	}
	return n, true
}

// millis is the time line states at m, l's match of it, in whole
// milliseconds: the seconds' digits, with the minutes and hours beside them,
// times 1000, plus the first three digits of the fraction, each at its place;
// or the whole number as it stands where the line states milliseconds, its
// fraction cut. Past int64 it is math.MaxInt64.
func (l *statedLine) millis(line []byte, m []int) int64 {
	whole, ok := digitsAt(line, m, l.sec)
	if !ok {
		return math.MaxInt64
	}
	if l.milli >= 0 && m[2*l.milli] >= 0 {
		return whole
	}
	for _, part := range [...]struct {
		group int
		secs  int64
	}{{l.min, 60}, {l.hour, 3600}} {
		n, ok := digitsAt(line, m, part.group)
		if !ok || n > (statedLimit-whole)/part.secs {
			return math.MaxInt64
		}
		whole += n * part.secs
	}
	ms := whole * 1000
	// A form with no fraction group has frac -1, as it may have no minutes.
	if l.frac >= 0 && m[2*l.frac] >= 0 {
		frac := line[m[2*l.frac]:m[2*l.frac+1]]
		scale := int64(100)
		for i := 0; i < len(frac) && i < 3; i++ {
			ms += int64(frac[i]-'0') * scale
			scale /= 10
		}
	}
	return ms
}
