package gateout

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestW8_ACRLFLineIsReadAsItsLine: a run whose output ends its lines with a
// carriage return and a newline (a Windows runner, a pty) is read as the same
// run with a newline alone. A pattern anchored at the line's end read no such
// line, while an open-ended one still did: dotnet test's "Test Run Aborted."
// went unread beside the open-ended "Passed!", and the run read as a pass.
// Break: drop trimCR from scan's loop.
func TestW8_ACRLFLineIsReadAsItsLine(t *testing.T) {
	const passed = "Passed!  - Failed:     0, Passed:     2, Skipped:     0, Total:     2, Duration: 4 ms - App.Tests.dll (net8.0)"
	for _, tc := range []struct{ name, program, output, kind string }{
		{"dotnet: aborted beside a pass", "dotnet", passed + "\r\nTest Run Aborted.\r\n", "summary_fail"},
		{"mix: the count line", "mix", "5 tests, 0 failures\r\n", "summary_pass"},
		{"mix: every test excluded", "mix", "5 tests, 0 failures, 5 excluded\r\n", "empty_run"},
		{"unittest: the verdict under the count", "unittest", "Ran 5 tests in 0.100s\r\n\r\nOK\r\n", "summary_pass"},
		{"unittest: every test skipped", "unittest", "Ran 2 tests in 0.100s\r\n\r\nOK (skipped=2)\r\n", "empty_run"},
		{"ctest: the skipped block", "ctest", "100% tests passed out of 1\r\n\r\nThe following tests did not run:\r\n\t  1 - a (Skipped)\r\n", "empty_run"},
		{"maven: the end line", "mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\r\n[INFO] BUILD SUCCESS\r\n", "summary_pass"},
		{"a carriage return inside the line", "mix", "5 tests,\r 0 failures\n", "no_summary"},
		{"two at the end", "mix", "5 tests, 0 failures\r\r\n", "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", tc.program, []byte(tc.output)), tc.kind, tc.program, nil)
		})
	}
	// A wrapper's output is signed by a line that ends the same way.
	signed := "Finished in 0.04 seconds (0.00s async, 0.04s sync)\r\n5 tests, 2 failures\r\n"
	want(t, Classify("test", Wrapper, []byte(signed)), "summary_fail", "mix", nil)
}

// TestW8_RecordedRunsReadTheSameWithCRLF: every recorded run under testdata
// reads as the same kind by the same row, and states the same time
// (Stated.Most), when each of its lines ends with a carriage return too.
// Break: trim the line in scan and not in a function that reads the lines
// after it (totalled, firstLine, skippedListed), or not in StatedMS.
func TestW8_RecordedRunsReadTheSameWithCRLF(t *testing.T) {
	programs := map[string]string{"maven": "mvn", "wr1": Wrapper}
	files, err := filepath.Glob(filepath.Join("testdata", "*", "*"))
	if err != nil || len(files) < 50 {
		t.Fatalf("%d files under testdata (%v), want the recorded runs", len(files), err)
	}
	var stated int64
	for _, file := range files {
		program := filepath.Base(filepath.Dir(file))
		if word, ok := programs[program]; ok {
			program = word
		}
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("\r")) {
			continue
		}
		lf, lfFacts := ClassifyStated("test", program, data)
		crlf, crlfFacts := ClassifyStated("test", program, bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n")))
		if lf.Kind != crlf.Kind || lf.Parser != crlf.Parser {
			t.Errorf("%s: %s by %s, and with CRLF %s by %s", file, lf.Kind, lf.Parser, crlf.Kind, crlf.Parser)
		}
		if lfFacts.Most != crlfFacts.Most {
			t.Errorf("%s: states %d ms, and with CRLF %d ms", file, lfFacts.Most, crlfFacts.Most)
		}
		stated += min(lfFacts.Most, 1)
	}
	if stated < 10 {
		t.Errorf("%d recorded runs state a time, want the rows' own to", stated)
	}
}

// TestW8_ACRLFRunStatesTheSameTime: the line that states a run's time is read
// from a CRLF output as from the same output with a newline alone. A stated
// line's pattern is anchored at its end, so the carriage return left the run
// stating no time, and the post hook had nothing to set beside the call's
// duration. Each row here states its time on a line no result line counts
// (StatedMS). Break: drop trimCR from StatedMS's loop.
func TestW8_ACRLFRunStatesTheSameTime(t *testing.T) {
	for _, tc := range []struct {
		program, output string
		want            int64
	}{
		{"go", "ok  \texample.com/a\t1.234s\n", 1234},
		{"unittest", "Ran 5 tests in 0.100s\n\nOK\n", 100},
		{"mvn", "[INFO] Tests run: 2, Failures: 0, Errors: 0, Skipped: 0\n[INFO] BUILD SUCCESS\n[INFO] Total time:  1.740 s\n", 1740},
		{"ctest", "100% tests passed, 0 tests failed out of 1\n\nTotal Test time (real) =   0.01 sec\n", 10},
	} {
		_, lf := ClassifyStated("test", tc.program, []byte(tc.output))
		_, crlf := ClassifyStated("test", tc.program, bytes.ReplaceAll([]byte(tc.output), []byte("\n"), []byte("\r\n")))
		if lf.Most != tc.want || crlf.Most != tc.want {
			t.Errorf("%s: states %d ms, and with CRLF %d ms, want %d for both", tc.program, lf.Most, crlf.Most, tc.want)
		}
	}
}

// TestW8_APatternGroupShortOfItsPairReadsNothing: total, verdict and skipList
// are each two patterns, and a row written with one of the two is read as
// nothing: no index past the group, and no pass. Break: read the second
// pattern without counting the group (tallied, worded, skippedListed).
func TestW8_APatternGroupShortOfItsPairReadsNothing(t *testing.T) {
	one := func(source string) []*regexp.Regexp { return compile(source) }
	var b *budget // none: a read held to no time
	for _, tc := range []struct {
		name string
		row  table
	}{
		{"a total with no count", table{program: "x", total: one(`^All tests$`)}},
		{"a verdict with no word", table{program: "x", verdict: one(`^All tests$`)}},
		{"a skip list with no entry", table{program: "x", tally: one(`^All tests$`), skipList: one(`^Skipped:$`)}},
		{"a skip list with a count", table{program: "x", tally: one(`^(\d+) tests$`), skipList: one(`^Skipped:$`)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, line := range []string{"All tests", "3 tests"} {
				if got := b.tallied(&tc.row, []byte(line), []byte("3 tests\nOK\nSkipped:\n\tone\n")); got != "" {
					t.Errorf("tallied(%q) = %q, want nothing read", line, got)
				}
			}
		})
	}
	if got := b.worded(one(`^Ran (\d+)$`), []byte("Ran 3"), []byte("OK\n")); got != "" {
		t.Errorf("worded with one pattern = %q, want nothing read", got)
	}
	if n, ok := b.skippedListed(&table{skipList: one(`^Skipped:$`)}, []byte("Skipped:\n\tone\n")); ok || n != 0 {
		t.Errorf("skippedListed with one pattern = %d, %v, want no count", n, ok)
	}
}

// TestW8_AStatedLineWithNoFractionGroupIsRead: a stated line whose form has no
// fraction group has frac -1, as one with no minutes has min -1, and its time
// is its whole seconds. Break: index the match by frac without the guard, and
// the read panics.
func TestW8_AStatedLineWithNoFractionGroupIsRead(t *testing.T) {
	lines := compileStated(`^took (?P<sec>\d+)s$`, `^took (?P<sec>\d+)\.(?P<frac>\d+)s$`)
	if lines[0].frac != -1 {
		t.Fatalf("frac = %d, want -1 for a form with no fraction group", lines[0].frac)
	}
	for line, want := range map[string]int64{"took 5s": 5000, "took 5.25s": 5250} {
		if ms, ok := lineMS(lines, []byte(line)); !ok || ms != want {
			t.Errorf("lineMS(%q) = %d, %v, want %d", line, ms, ok, want)
		}
	}
}
