package gateout

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// Row T88 (rulings 157 to 159): go ends a test binary or a build that a signal
// stopped with its package FAIL line, so on a call the hook read is_interrupt
// true a failing summary that holds no line only a failing run prints is the
// trace of the stop (ReasonInterruptTrace). The table is not touched
// (TestGO10_TablesPinned): the verdict lines are read beside it (Stated.Verdict).

// TestT88_AVerdictLineIsOneOfTwoPrefixes: ClassifyStated sets Verdict for a line
// that starts "--- FAIL" or "*** Test killed" and for no package FAIL line,
// whatever the table read of the text: a verdict line the table has no row for
// (the timeout's) still counts, and a text the table reads as a failing summary
// without one does not. Controls: the kind the table gives is the one it gave
// before, so a row that holds Verdict true and a wrong kind is a different
// defect than the one a Verdict row finds.
func TestT88_AVerdictLineIsOneOfTwoPrefixes(t *testing.T) {
	const pkgFail = "FAIL\tpkg\t0.512s\n"
	for _, c := range []struct {
		name, text string
		verdict    bool
		kind       string
	}{
		{"a test's own failure line, then the package line",
			"--- FAIL: TestNew (0.00s)\n    b_test.go:7: got 2, want 3\n" + pkgFail, true, "summary_fail"},
		{"a failure line after the signal and the package line",
			"signal: interrupt\n" + pkgFail + "--- FAIL: TestNew (0.00s)\n", true, "summary_fail"},
		{"the go tool's timeout line, then the package line",
			"*** Test killed with quit: ran too long (10m0s).\nFAIL\tpkg\t600.003s\n", true, "summary_fail"},
		{"the timeout line alone, which no row of the table reads",
			"*** Test killed with quit: ran too long (10m0s).\n", true, "no_summary"},
		{"a failure line alone, which the table reads as a fail line",
			"--- FAIL: TestNew (0.00s)\n", true, "fail_line"},
		{"the signal and the package line",
			"signal: interrupt\n" + pkgFail, false, "summary_fail"},
		{"the signal and a bare FAIL line",
			"signal: interrupt\nFAIL\n", false, "summary_fail"},
		{"a build failure",
			"# pkg\na/a.go:3:9: undefined: G\nFAIL\tpkg [build failed]\n", false, "summary_fail"},
		{"a setup failure",
			"a/a.go:3:8: package nosuch is not in std\nFAIL\tpkg [setup failed]\n", false, "summary_fail"},
		{"an indented line does not start with the words",
			"    --- FAIL: TestNew/sub (0.00s)\n" + pkgFail, false, "summary_fail"},
		{"a passing package",
			"ok\tpkg\t0.01s\n", false, "summary_pass"},
		{"no text", "", false, "no_summary"},
	} {
		out, facts := ClassifyStated("test", "go", []byte(c.text))
		if facts.Verdict != c.verdict {
			t.Errorf("%s: Verdict = %v, want %v", c.name, facts.Verdict, c.verdict)
		}
		if out.Kind != c.kind || out.Parser != "go" {
			t.Errorf("%s: read kind %q parser %q, want %q and go: the table's read is not this row's to change", c.name, out.Kind, out.Parser, c.kind)
		}
	}
}

// TestT88_ClassifyReadsNoVerdictWhereNoFactsAreAsked: Classify, which keeps no
// Stated, gives the read it gave before for a text that holds a verdict line.
// The bit is the stated read's alone and is dropped with it.
func TestT88_ClassifyReadsNoVerdictWhereNoFactsAreAsked(t *testing.T) {
	want(t, Classify("test", "go", []byte("--- FAIL: TestNew (0.00s)\nFAIL\tpkg\t0.512s\n")), "summary_fail", "go", nil)
	want(t, Classify("test", "go", []byte("*** Test killed with quit: ran too long (10m0s).\n")), "no_summary", "go", nil)
}

// TestT88_TheTraceIsOneUnreadReasonUnderTheRunnersWord: InterruptTrace is
// unread with the reason interrupt_trace under the parser it is given, with no
// counts, and Trace reads that and nothing else, the other two reasons of the
// same kind and a failing summary of the same parser among them.
func TestT88_TheTraceIsOneUnreadReasonUnderTheRunnersWord(t *testing.T) {
	got := InterruptTrace("go")
	want(t, got, "unread", "go", stringPointer("interrupt_trace"))
	if got.Counts != nil {
		t.Errorf("counts = %+v, want none: a trace states no count", got.Counts)
	}
	if !Trace(&got.GateOutput) {
		t.Errorf("Trace(InterruptTrace) = false, want true")
	}
	if p := InterruptTrace("pytest"); p.Parser != "pytest" {
		t.Errorf("parser = %q, want the one given", p.Parser)
	}
	longer, printed := LongerThanCall("go"), PassAndPrintedFail("go")
	for name, o := range map[string]*store.GateOutput{
		"nil":                   nil,
		"a failing summary":     {Kind: "summary_fail", Parser: "go"},
		"unread, no reason":     {Kind: "unread", Parser: "go"},
		"longer_than_call":      &longer.GateOutput,
		"pass_and_printed_fail": &printed.GateOutput,
	} {
		if Trace(o) {
			t.Errorf("%s: Trace = true, want false", name)
		}
	}
}

// TestT88_ATraceIsNoRunnersReadOfAWrappersOutput: RunnerRead, the word that
// binds a gate to a wrapper's call, refuses a trace as it refuses longer_than_call
// and pass_and_printed_fail; the failing summary of the same parser is the control
// that a runner's read of the word go is one.
func TestT88_ATraceIsNoRunnersReadOfAWrappersOutput(t *testing.T) {
	trace := InterruptTrace("go")
	if RunnerRead(&trace.GateOutput) {
		t.Errorf("RunnerRead(trace) = true, want false: no gate binds a call whose only failing line is the stop")
	}
	control := store.GateOutput{Kind: "summary_fail", Parser: "go"}
	if !RunnerRead(&control) {
		t.Errorf("RunnerRead(go failing summary) = false, want true: the control of this row")
	}
}

// TestT88_ReasonsIsTheSixWordsTheCheckReads: the list the consent text's words
// read (Reasons) is the five of before and interrupt_trace, in that order, and
// leaves out verify_off, which has no producer.
func TestT88_ReasonsIsTheSixWordsTheCheckReads(t *testing.T) {
	words := []string{"budget", "too_large", "decode", "longer_than_call", "pass_and_printed_fail", "interrupt_trace"}
	if got := Reasons(); !slices.Equal(got, words) {
		t.Errorf("Reasons() = %v, want %v", got, words)
	}
}
