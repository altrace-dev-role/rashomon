// Package gateout classifies bounded test-runner output for gate records.
// It is a pure function: the caller supplies the runner kind, normalized
// program and bytes, and no output text is retained (archive 2.2.10, D22).
package gateout

import (
	"bytes"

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
// does not decode as text. ReasonLongerThanCall (stated.go) is the fourth.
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
	return []string{ReasonBudget, ReasonTooLarge, ReasonDecode, ReasonLongerThanCall}
}

// Classify reports the table-driven result of test runner output. Build,
// lint, typecheck and scan runners, which have no table of their own, and
// unknown programs do not scan text. The scan is O(len(text)) with no
// per-line allocation; inputs over MaxScanBytes are unread. A
// delegate's or a wrapper's output is scanned twice: once for the rows whose
// signature it holds, then by those rows. A row whose only line there says it
// ran no test (ranNone) reads as empty or failed there, never as passed.
func Classify(kind, program string, text []byte) store.GateOutput {
	return classify(kind, program, text, nil)
}

// classify is Classify, and where facts is not nil it also records there what
// each line the read counts as pass or failing states of its run's time
// (Stated): the counted lines are the ones this loop reads, so they are
// Classify's own.
func classify(kind, program string, text []byte, facts *Stated) store.GateOutput {
	switch kind {
	case "test", "build", "lint", "typecheck", "scan":
	default:
		return store.GateOutput{Kind: "unattributable"}
	}
	if kind != "test" {
		return store.GateOutput{Kind: "no_summary", Parser: program}
	}
	if len(text) > MaxScanBytes {
		reason := ReasonTooLarge
		return store.GateOutput{Kind: "unread", Reason: &reason}
	}

	wrapper := program == Wrapper
	row := findProgram(program)
	if row == nil && !wrapper {
		return store.GateOutput{Kind: "unattributable"}
	}
	// The rows a delegated line may match, by index; ranNone's rows match
	// only as empty or fail (signedRows).
	var counted, ranNone uint32
	if wrapper || row.delegate {
		row = nil
		counted, ranNone = signedRows(text, wrapper)
		if wrapper && counted|ranNone == 0 {
			return store.GateOutput{Kind: "no_summary", Parser: program}
		}
	}

	var pass, fail, failLine, empty bool
	var passParser, failParser, failLineParser, emptyParser string
	var summaries summaryCounts // pytest's summary counts (item 7 R1)
	for len(text) > 0 {
		line := text
		if i := bytes.IndexByte(text, '\n'); i >= 0 {
			line, text = text[:i], text[i+1:]
		} else {
			text = nil
		}
		parser, result := matchLine(line, row)
		if row == nil {
			parser, result = matchDelegatedLine(line, counted, ranNone)
		}
		summaries.read(line, parser, result)
		switch result {
		case "empty":
			empty = true
			if emptyParser == "" {
				emptyParser = parser
			}
		case "fail":
			fail = true
			if failParser == "" {
				failParser = parser
			}
			facts.failing(parser, line)
		case "fail_line":
			failLine = true
			if failLineParser == "" {
				failLineParser = parser
			}
			facts.failing(parser, line)
		case "pass":
			pass = true
			if passParser == "" {
				passParser = parser
			}
			facts.passing(parser, line)
		}
	}

	if fail {
		parser := fallback(failParser, program)
		return store.GateOutput{Kind: "summary_fail", Parser: parser, Counts: summaries.of(parser, "fail")}
	}
	if failLine {
		return store.GateOutput{Kind: "fail_line", Parser: fallback(failLineParser, program)}
	}
	if pass {
		parser := fallback(passParser, program)
		return store.GateOutput{Kind: "summary_pass", Parser: parser, Counts: summaries.of(parser, "pass")}
	}
	if empty {
		return store.GateOutput{Kind: "empty_run", Parser: fallback(emptyParser, program)}
	}
	if wrapper {
		// A runner signed the output and printed no outcome line: it ran here,
		// and how it ended is not in what the wrapper kept.
		rows := tables()
		for i := range rows {
			if (counted|ranNone)&(1<<i) != 0 {
				return store.GateOutput{Kind: "no_summary", Parser: rows[i].program}
			}
		}
	}
	return store.GateOutput{Kind: "no_summary", Parser: program}
}

// signedRows is the set of rows, as bits by index, whose lines count in a
// delegate's or, with wrapper, a wrapper's output: each runner row with a
// signature line in text; for a delegate, also every row with no signature,
// its own markers among them, as before signatures (WRAPPER-RUN1, D3). One
// pass, which ends once every signed row is found. ranNone is the rows with
// no signature line in text and a ranNone line (tables.go): their empty and
// fail lines count, and never their pass lines.
func signedRows(text []byte, wrapper bool) (counted, ranNone uint32) {
	rows := tables()
	var open uint32
	for i := range rows {
		switch {
		case len(rows[i].sig) > 0:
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
		for i := range rows {
			if open&(1<<i) == 0 {
				continue
			}
			if matches(rows[i].sig, line) {
				counted, open = counted|1<<i, open&^(1<<i)
			} else if matches(rows[i].ranNone, line) {
				ranNone |= 1 << i
			}
		}
	}
	return counted, ranNone &^ counted
}

func fallback(parser, program string) string {
	if parser != "" {
		return parser
	}
	return program
}

func matchLine(line []byte, row *table) (string, string) {
	if row == nil {
		return "", ""
	}
	if matches(row.empty, line) {
		return row.program, "empty"
	}
	if matches(row.fail, line) {
		return row.program, "fail"
	}
	if matches(row.failLine, line) {
		return row.program, "fail_line"
	}
	if matches(row.pass, line) {
		return row.program, "pass"
	}
	return "", ""
}

// matchDelegatedLine is the first row of counted or ranNone (signedRows) that
// matches line, and its result; a ranNone row's pass is no match.
func matchDelegatedLine(line []byte, counted, ranNone uint32) (string, string) {
	rows := tables()
	for i := range rows {
		if (counted|ranNone)&(1<<i) == 0 {
			continue
		}
		candidate := &rows[i]
		// A delegate row has only fail patterns: the delegate's own failure
		// markers, which apply to a run of any delegate (make runs npm).
		parser, result := matchLine(line, candidate)
		if result == "pass" && ranNone&(1<<i) != 0 {
			continue
		}
		if result != "" {
			return parser, result
		}
	}
	return "", ""
}
