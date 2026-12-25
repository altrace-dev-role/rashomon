package gateout

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// TestW9_ACountPastNineDigitsIsNoCount: a pytest summary is kept as numbers
// only where each, and the sum of two under one word, is at most nine digits.
// The kind is read all the same. The largest int and one more beside it wrapped
// to a negative count. Break: bound a count by strconv alone.
func TestW9_ACountPastNineDigitsIsNoCount(t *testing.T) {
	for _, tc := range []struct {
		output string
		passed int // -1 for no counts
	}{
		{"9223372036854775807 passed, 1 passed in 0.1s", -1},
		{"1000000000 passed in 0.1s", -1},
		{"999999999 passed, 1 passed in 0.1s", -1},
		{"999999999 passed in 0.1s", 999999999},
		{"1 passed, 1000000000 warnings in 0.1s", -1}, // no field keeps warnings, so no sum refuses it
		{"2 passed, 1 passed in 0.1s", 3},
	} {
		got := Classify("test", "pytest", []byte(tc.output))
		if got.Kind != "summary_pass" {
			t.Errorf("%q: read as %s, want summary_pass", tc.output, got.Kind)
		}
		switch {
		case tc.passed < 0 && got.Counts != nil:
			t.Errorf("%q: %d passed, want no counts", tc.output, *got.Counts.Count("passed"))
		case tc.passed >= 0 && (got.Counts == nil || *got.Counts.Count("passed") != tc.passed):
			t.Errorf("%q: counts %+v, want %d passed", tc.output, got.Counts, tc.passed)
		}
	}
}

// TestW9_ALookAheadAsksTheClock: what is read past a count line, for the
// block that lists its skipped tests or for its verdict, is held to the scan's
// budget as the scan's own lines are: it stops at the first late answer. Each
// read to the end of the output, up to a megabyte, and only then did the scan
// ask. Break: drop b.over from skippedListed or firstLine.
func TestW9_ALookAheadAsksTheClock(t *testing.T) {
	deadline := time.Unix(1000, 0)
	asked := 0
	late := func() time.Time { asked++; return deadline.Add(1) }
	b := within(deadline, late)
	lines := []byte(strings.Repeat("a label's summary\n", MaxScanBytes/18) + "The following tests did not run:\n\t  1 - a (Skipped)\n")
	if n, ok := b.skippedListed(findProgram("ctest"), lines); ok || n != 0 || asked != 1 {
		t.Errorf("skippedListed past the deadline = %d, %v with the clock asked %d times, want no count and one", n, ok, asked)
	}
	asked, b = 0, within(deadline, late)
	if line := b.firstLine(append(bytes.Repeat([]byte("\n"), MaxScanBytes), "OK"...)); line != nil || asked != 1 {
		t.Errorf("firstLine past the deadline = %q with the clock asked %d times, want none and one", line, asked)
	}
	for program, text := range map[string]string{
		"ctest":    "100% tests passed, 0 tests failed out of 2\n" + string(lines[:64<<10]),
		"unittest": "Ran 5 tests in 0.100s\n" + strings.Repeat("\n", 64<<10) + "OK\n",
	} {
		if out := ClassifyWithin("test", program, []byte(text), deadline, late); out.Kind != "unread" || out.Reason == nil || *out.Reason != ReasonBudget {
			t.Errorf("%s: %s past the deadline, want unread for its budget", program, out.Kind)
		}
		if out := ClassifyWithin("test", program, []byte(text), deadline, func() time.Time { return deadline }); out.Kind != "summary_pass" {
			t.Errorf("%s: %s in time, want summary_pass", program, out.Kind)
		}
	}
}
