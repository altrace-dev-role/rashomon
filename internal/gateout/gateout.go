// Package gateout classifies bounded test-runner output for gate records.
// It is a pure function: the caller supplies the runner kind, normalized
// program and bytes, and no output text is retained (archive 2.2.10, D22).
package gateout

import (
	"bytes"
	"regexp"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// MaxScanBytes bounds the runner output scanned for a gate result (D22).
const MaxScanBytes = 1 << 20

// Wrapper is the program Classify reads a call's output as where its line
// names no runner: a script, a shell, a program no list knows (WRAPPER-RUN1).
// It is read as a delegate's output is, by every runner row, and a row counts
// only where its signature is in the output; no delegate's marker counts, and
// no table is keyed by the word. A result no row decided names Wrapper as its
// parser, or the first row signed in it.
const Wrapper = "wrapper"

// The gate_output kinds a masked runner's printed exit status gives
// (STATUS-PROBE): the status the line printed was 0, or was not. They are not
// Classify's, whose words read a summary; the post hook writes them where
// shape.PrintedStatus reads a status, with ParserExitStatus as the parser.
const (
	KindPrintedPass  = "printed_pass"
	KindPrintedFail  = "printed_fail"
	ParserExitStatus = "exit_status"
)

// Kinds is the closed vocabulary of gate_output.kind (store.GateOutput), every
// word any writer gives it: Classify's, unread, and the printed pair. Each is
// disclosed in the consent text's STORED paragraph (TestFF1_EveryGateOutputKindIsDisclosed).
func Kinds() []string {
	return []string{"summary_pass", "summary_fail", "fail_line", "empty_run", "no_summary", "unattributable", "unread",
		KindPrintedPass, KindPrintedFail}
}

// The reasons a gate run's output is unread (store.GateOutput.Reason): the
// capture started past its budget, the output is over MaxScanBytes, or it
// does not decode as text. ReasonLongerThanCall, ReasonPassAndPrintedFail and
// ReasonInterruptTrace (stated.go) are the fourth, the fifth and the sixth.
const (
	ReasonBudget   = "budget"
	ReasonTooLarge = "too_large"
	ReasonDecode   = "decode"
)

// Reasons is the closed vocabulary of gate_output.reason, every word a writer
// gives it, as Kinds is of kind: a test that maps each reason to the consent
// text's words reads this list. verify_off is a word of the schema with no
// producer (store.GateOutput), so it is not here.
func Reasons() []string {
	return []string{ReasonBudget, ReasonTooLarge, ReasonDecode, ReasonLongerThanCall, ReasonPassAndPrintedFail, ReasonInterruptTrace}
}

// Classify reports the table-driven result of a runner's output. A test run is
// read by the test rows, and a lint, typecheck or scan run by the rows of its
// own kind (table.kind). A build, a check runner no row names (flake8,
// semgrep: no_summary) and an unknown program scan no text. The scan is
// O(len(text)) with no per-line allocation; inputs over MaxScanBytes are unread. A
// delegate's or a wrapper's output is scanned twice: once for the rows whose
// signature it holds, then by those rows. There a row's pass is its
// delegatedPass lines where it has them (pytest: a whole summary line with
// passed among its outcomes), so a line that starts as a pass and goes on
// with anything else is no pass.
func Classify(kind, program string, text []byte) Output {
	var out Output
	out.GateOutput = classify(kind, program, text, nil, &out.Counts)
	return out
}

// ClassifyWithin is Classify held to the caller's time: now is the caller's
// clock, asked as the scan goes and not before it (budget), and an output
// still being read after deadline is unread, budget, whatever its lines so
// far said. A caller that checks its deadline only before the read (the
// hook's gateOutputBudget) is not held to it by a megabyte of lines no row
// matches, which a delegate's or a wrapper's read takes every row to twice.
// With the deadline never reached it is Classify, and so it is with a nil now:
// a caller with no clock holds the scan to no time.
func ClassifyWithin(kind, program string, text []byte, deadline time.Time, now func() time.Time) Output {
	var out Output
	out.GateOutput = classifyWithin(kind, program, text, nil, &out.Counts, within(deadline, now))
	return out
}

// budget is the time a scan may take: a deadline and the clock that tells it,
// nil where the scan has none. The clock is asked once for each budgetStride
// bytes a scan has matched lines of (over), so that a megabyte of short lines
// asks it a few hundred times and a megabyte in one line once for each row
// that reads it; spent stays set from the first answer past the deadline. The
// stride alone would never ask of an output under it, however slow its read
// was, so each pass also asks once at its end, whatever it matched (late).
type budget struct {
	deadline time.Time
	now      func() time.Time
	read     int // bytes matched since the clock was last asked
	spent    bool
}

// within is the budget of a scan held to deadline by now's clock, nil, which
// is no budget, where the caller has no clock.
func within(deadline time.Time, now func() time.Time) *budget {
	if now == nil {
		return nil
	}
	return &budget{deadline: deadline, now: now}
}

// late asks the clock, whatever has been matched since it was last asked, and
// reports the deadline passed: the question a pass ends on. over asks only at
// each stride, so a pass that ended inside one was never held to its time
// (RT6-1b H1: `over(0)` past the signature pass asked nothing).
func (b *budget) late() bool {
	if b == nil {
		return false
	}
	if !b.spent {
		b.read = 0
		b.spent = b.now().After(b.deadline)
	}
	return b.spent
}

// budgetStride is how many bytes a scan matches between two readings of the
// clock: about a tenth of a millisecond of the slowest row's patterns.
const budgetStride = 4 << 10

// over counts n more bytes matched and reports the deadline passed.
func (b *budget) over(n int) bool {
	if b == nil || b.spent {
		return b != nil
	}
	if b.read += n; b.read < budgetStride {
		return false
	}
	b.read = 0
	b.spent = b.now().After(b.deadline)
	return b.spent
}

// unreadBudget is the result of a scan its budget ended: nothing it read is
// kept, since a pass may not rest on lines that were not read.
func unreadBudget() store.GateOutput {
	reason := ReasonBudget
	return store.GateOutput{Kind: "unread", Reason: &reason}
}

// Output is a read of a gate run's output: the record's gate_output words,
// and the numbers of the summary line whose words decided the kind (item 7
// R1), nil where none did or it printed no counts. The record keeps the two
// apart, gate_output and gate_counts (store.Execution), since record scope v5
// alone keeps the counts (STORE-SCHEMA11).
type Output struct {
	store.GateOutput
	Counts *store.GateCounts
}

// classify is Classify, and where facts is not nil it also records there what
// each line the read counts as pass or failing states of its run's time
// (Stated): the counted lines are the ones this loop reads, so they are
// Classify's own. It sets *counts only on a summary's kind. It decides which
// runs are read, and scan reads them.
func classify(kind, program string, text []byte, facts *Stated, counts **store.GateCounts) store.GateOutput {
	return classifyWithin(kind, program, text, facts, counts, nil)
}

// classifyWithin is classify with the time its scan may take, b, nil for none
// (ClassifyWithin).
func classifyWithin(kind, program string, text []byte, facts *Stated, counts **store.GateCounts, b *budget) store.GateOutput {
	switch kind {
	case "test", "build", "lint", "typecheck", "scan":
	default:
		return store.GateOutput{Kind: "unattributable"}
	}
	row := findProgram(program)
	if row.checks(kind) {
		return scan(kind, program, row, text, facts, counts, b)
	}
	if kind != "test" {
		return store.GateOutput{Kind: "no_summary", Parser: program}
	}
	return scan(kind, program, row, text, facts, counts, b)
}

// scan is classify's read of text, the output of a run of kind whose program
// is row's, nil for Wrapper and for a program no row names. A row of another
// kind than the run's does not read it. b is the time both of its passes may
// take together, the signature pass and the read (budget): past it the output
// is unread, budget.
func scan(kind, program string, row *table, text []byte, facts *Stated, counts **store.GateCounts, b *budget) store.GateOutput {
	if len(text) > MaxScanBytes {
		reason := ReasonTooLarge
		return store.GateOutput{Kind: "unread", Reason: &reason}
	}

	wrapper := program == Wrapper
	if !wrapper && (row == nil || !row.countsIn(kind)) {
		return store.GateOutput{Kind: "unattributable"}
	}
	// The rows a delegated line may match, by index (signedRows), found
	// within the scan's budget, as each line is then matched within it
	// (matchDelegatedLine).
	signedRows, matchDelegatedLine := b.signedRows, b.matchDelegatedLine
	var counted uint64
	if wrapper || row.delegate {
		row = nil
		counted = signedRows(text, kind, wrapper)
		if b.late() {
			return unreadBudget()
		}
		if wrapper && counted == 0 {
			return store.GateOutput{Kind: "no_summary", Parser: program}
		}
	}

	var pass, fail, failLine, empty, ran bool
	var passParser, failParser, failLineParser, emptyParser string
	var summaries summaryCounts // pytest's summary counts (item 7 R1)
	var ends endTrack           // the rows with end lines, by line number (table.ends)
	for n := 1; len(text) > 0; n++ {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		if b.over(len(line) + 1) {
			return unreadBudget()
		}
		line = trimCR(line)
		if facts != nil && !facts.Verdict {
			facts.Verdict = verdictLine(line)
		}
		parser, result := b.matchLine(line, text, row)
		if row == nil {
			parser, result = matchDelegatedLine(line, text, counted)
		}
		// A row with end lines holds its pass and its empty lines until its end
		// line stands after the last of them (endTrack). Held, they record no
		// stated time (Stated.passing): the rows with end lines state theirs on
		// a line that is no result, which StatedMS reads.
		if result == "pass" || result == "empty" || result == "ended" || result == "unproven" {
			if slot := endSlot(parser); slot >= 0 {
				ends.note(slot, parser, result, n)
				result = ""
			}
		}
		summaries.read(line, parser, result)
		switch result {
		case "empty":
			empty, emptyParser = true, fallback(emptyParser, parser)
		case "fail":
			fail, failParser = true, fallback(failParser, parser)
			facts.failing(parser, line)
		case "fail_line":
			failLine, failLineParser = true, fallback(failLineParser, parser)
			facts.failing(parser, line)
		case "pass":
			pass, passParser = true, fallback(passParser, parser)
			facts.passing(parser, line)
		case "ran":
			ran = true
		}
	}
	// The read's own end: a last line whose rows ran the budget out
	// (matchDelegatedLine) was not read, and no pass rests on it.
	if b.late() {
		return unreadBudget()
	}

	// What a row with end lines held counts where its end line stands after its
	// last result line, and says nothing of the run where it does not.
	heldPass, heldEmpty := ends.closed()
	pass, passParser = pass || heldPass != "", fallback(passParser, heldPass)
	empty, emptyParser = empty || heldEmpty != "", fallback(emptyParser, heldEmpty)

	if fail {
		parser := fallback(failParser, program)
		*counts = summaries.of(parser, "fail")
		return store.GateOutput{Kind: "summary_fail", Parser: parser}
	}
	if failLine {
		return store.GateOutput{Kind: "fail_line", Parser: fallback(failLineParser, program)}
	}
	if pass {
		parser := fallback(passParser, program)
		*counts = summaries.of(parser, "pass")
		return store.GateOutput{Kind: "summary_pass", Parser: parser}
	}
	// A line that says tests ran stands against an empty line as a pass line
	// does (table.ran): the output then names no run that ran nothing.
	if empty && !ran {
		return store.GateOutput{Kind: "empty_run", Parser: fallback(emptyParser, program)}
	}
	if wrapper {
		// A runner signed the output and printed no outcome line: it ran here,
		// and how it ended is not in what the wrapper kept.
		rows := tables()
		for i := range rows {
			if counted&(1<<i) != 0 {
				return store.GateOutput{Kind: "no_summary", Parser: rows[i].program}
			}
		}
	}
	return store.GateOutput{Kind: "no_summary", Parser: program}
}

// verdictLine reports a line only a go test run itself prints when it fails
// (Stated.Verdict): one that starts "--- FAIL", a test that failed, or "***
// Test killed", the go tool's own timeout ending the run. The line is read
// whole from its first byte, as go's fail line pattern is (tables.go), so a
// subtest's indented line is not one: its test's own "--- FAIL" is. The
// package FAIL lines are not verdict lines.
func verdictLine(line []byte) bool {
	return bytes.HasPrefix(line, []byte("--- FAIL")) || bytes.HasPrefix(line, []byte("*** Test killed"))
}

// signedRows is the set of rows, as bits by index, whose lines count in a
// delegate's or, with wrapper, a wrapper's output: each runner row with a
// signature line in text, for a wrapper a failing run's own among them
// (table.failSig); for a delegate, also every row with no signature, its own
// markers among them, as before signatures (WRAPPER-RUN1, D3). Only the rows
// that read a run of kind count (countsIn): a test script that runs ruff first
// is not signed by it, and matchDelegatedLine reads the rows counted here and
// no other. One pass, which ends once every signed row is found, or where the
// scan's budget ends (b, nil for none: over), each row's read of a line
// counted against it; scan then reads b and keeps none of what was counted.
func (b *budget) signedRows(text []byte, kind string, wrapper bool) (counted uint64) {
	rows := tables()
	var open uint64
	for i := range rows {
		switch {
		case !rows[i].countsIn(kind):
			// Another kind's row: neither counted nor looked for.
		case len(rows[i].sig) > 0, wrapper && len(rows[i].failSig) > 0:
			open |= 1 << i
		case !wrapper:
			counted |= 1 << i
		}
	}
	for len(text) > 0 && open != 0 {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		line = trimCR(line)
		for i := range rows {
			if open&(1<<i) == 0 {
				continue
			}
			if b.over(len(line) + 1) {
				return counted
			}
			if matches(rows[i].sig, line) || wrapper && matches(rows[i].failSig, line) {
				counted, open = counted|1<<i, open&^(1<<i)
			}
		}
	}
	return counted
}

// trimCR is line without the carriage return a CRLF output leaves at its end.
// A pattern anchored at the line's end reads no line that keeps one, while an
// open-ended pattern still does, so dotnet test's "Test Run Aborted." went
// unread beside its "Passed!" (rules version 37). One alone is cut: a line that
// ends in two is no line a runner prints.
func trimCR(line []byte) []byte {
	if n := len(line); n > 0 && line[n-1] == '\r' {
		return line[:n-1]
	}
	return line
}

func fallback(parser, program string) string {
	if parser != "" {
		return parser
	}
	return program
}

// matchLine is row's result for line, where rest is the output after it: the
// loop that calls it has cut line off the front of its text already, so what it
// passes is the lines the one that follows reads ahead (matchRow).
func (b *budget) matchLine(line, rest []byte, row *table) (string, string) {
	if row == nil {
		return "", ""
	}
	return b.matchRow(line, rest, row, row.pass, true)
}

// matchRow is row's result for line, with pass as the row's pass lines: its
// empty lines first, then fail (and directFail, where direct says the output
// is the run's own and no delegate's or wrapper's), then failLine, then the
// lines that leave a run unproven (unproven, and directFail where the output is
// no run's own: there the line fails nothing and the row's pass is not proven),
// then tally, then pass, then ran, then ends. An end line's result is "ended",
// and an unproven line's "unproven". rest is the output after line, which only
// a tally line reads (tallied): a row's count of skipped tests may stand in
// lines below its count line. b is the scan's budget, which those lines are
// counted against.
func (b *budget) matchRow(line, rest []byte, row *table, pass []*regexp.Regexp, direct bool) (string, string) {
	if matches(row.empty, line) {
		return row.program, "empty"
	}
	if matches(row.fail, line) || direct && matches(row.directFail, line) {
		return row.program, "fail"
	}
	if matches(row.failLine, line) {
		return row.program, "fail_line"
	}
	if matches(row.unproven, line) || !direct && matches(row.directFail, line) {
		return row.program, "unproven"
	}
	if result := b.tallied(row, line, rest); result != "" {
		return row.program, result
	}
	if matches(pass, line) {
		return row.program, "pass"
	}
	if matches(row.ran, line) {
		return row.program, "ran"
	}
	if matches(row.ends, line) {
		return row.program, "ended"
	}
	return "", ""
}

// matchDelegatedLine is the first row of counted (signedRows) that matches
// line, and its result; rest is the output after line (matchRow). A row's pass
// there is its delegatedPass lines where it has them, else its pass lines.
// Each row's read of the line is counted against the scan's budget (b, nil
// for none: over), as signedRows counts its own: the scan's loop counts a
// line once, and here every counted row matches it, so a megabyte no row
// matches cost the rows' number of times the bytes the budget had counted.
// Past the budget the line reads as nothing, and scan, which asks the budget
// before its next line and at its end, keeps nothing of the read.
func (b *budget) matchDelegatedLine(line, rest []byte, counted uint64) (string, string) {
	rows := tables()
	for i := range rows {
		if counted&(1<<i) == 0 {
			continue
		}
		if b.over(len(line) + 1) {
			return "", ""
		}
		candidate := &rows[i]
		pass := candidate.pass
		if len(candidate.delegatedPass) > 0 {
			pass = candidate.delegatedPass
		}
		// A delegate row has only fail patterns: the delegate's own failure
		// markers, which apply to a run of any delegate (make runs npm). A
		// runner row's directFail lines fail nothing here, because the output
		// is not the runner's own; they are read all the same and leave the
		// row's run unproven (see matchRow).
		parser, result := b.matchRow(line, rest, candidate, pass, false)
		if result != "" {
			return parser, result
		}
	}
	return "", ""
}
