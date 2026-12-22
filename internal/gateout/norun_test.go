package gateout

import (
	"os"
	"path/filepath"
	"testing"
)

// The rows for node's test runner and unittest. A run that ran no test (no
// test file, every test skipped, a filter that matched none) reads empty_run
// where the runner's own words say so, a run that failed reads summary_fail,
// and a run that ran reads as it did before the rows (no_summary for
// unittest, which prints no verdict a pipe cannot cut from its count line).
// Every file under testdata/node and testdata/unittest is a real run's
// stream, with the CI runner's home directory written as ~, the form the
// scrub tool writes and the fixture scan asks of a recording; each test
// names the tool, its version and the command.

func recorded(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func joined(parts ...[]byte) []byte {
	var out []byte
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// TestMO1_NodeTestIsReadByItsCountLines: node --test prints one set of count
// lines for the run, and the same lines under both reporters. The tap files
// are node v22.24.0 with --test-reporter=tap (its default off a terminal), the
// spec files node v24.24.0 with --test-reporter=spec (its default off a
// terminal); both were recorded on the CI runner (image ubuntu24 20261129.29.1),
// stdout, with stderr empty, in a project of two tests: none (no test file,
// exit 0), two that pass (exit 0), two that are skipped (exit 0), and one that
// passes beside one that fails (exit 1). Each reads as the same kind by its own
// row, through npm and as a wrapper's output. Break: drop a count pattern, a
// marker, or the row's signature.
func TestMO1_NodeTestIsReadByItsCountLines(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"tap-empty.txt", "empty_run"}, {"tap-pass.txt", "summary_pass"},
		{"tap-skipped.txt", "empty_run"}, {"tap-fail.txt", "summary_fail"},
		{"spec-empty.txt", "empty_run"}, {"spec-pass.txt", "summary_pass"},
		{"spec-skipped.txt", "empty_run"}, {"spec-fail.txt", "summary_fail"},
	} {
		data := recorded(t, "node", tc.file)
		for _, program := range []string{"node", "npm", Wrapper} {
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, "node", nil)
			})
		}
	}
}

// TestMO1_ANodeCountLineSaysWhatRan: a run read for its pass count is empty
// only at zero passed, and a failed or cancelled test outranks that at any
// count of one or more. The spec reporter's marker is U+2139, written \u2139.
// Break: let a pass count of ten read as zero, a zero count of failures fail,
// or drop the cancelled count.
func TestMO1_ANodeCountLineSaysWhatRan(t *testing.T) {
	for _, tc := range []struct{ name, output, kind string }{
		{"two passed", "# pass 2\n", "summary_pass"},
		{"ten passed, a zero inside the count", "# pass 10\n", "summary_pass"},
		{"none passed", "# pass 0\n", "empty_run"},
		{"spec form, none passed", "\u2139 pass 0\n", "empty_run"},
		{"spec form, three passed", "\u2139 pass 3\n", "summary_pass"},
		{"a failure outranks none passed", "# pass 0\n# fail 1\n", "summary_fail"},
		{"spec form, a failure outranks none passed", "\u2139 pass 0\n\u2139 fail 2\n", "summary_fail"},
		{"a cancelled test outranks none passed", "# pass 0\n# cancelled 1\n", "summary_fail"},
		{"zero failed and zero cancelled fail nothing", "# pass 1\n# fail 0\n# cancelled 0\n", "summary_pass"},
		{"a zero skipped is no count of anything", "# skipped 0\n# todo 0\n", "no_summary"},
		{"a pass line outranks an empty one", "# pass 0\n# pass 3\n", "summary_pass"},
		{"another marker", "* pass 2\n", "no_summary"},
		{"indented", "  # pass 2\n", "no_summary"},
		{"more after the count", "# pass 2 of 3\n", "no_summary"},
		{"a count that is not a number", "# pass many\n", "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "node", []byte(tc.output)), tc.kind, "node", nil)
		})
	}
}

// TestMO1_ANodeRowReadsAnotherOutputOnlyWhereItSigned: in a delegate's or a
// wrapper's output the node row counts where its duration line is, the one
// count line another TAP printer does not print. tape prints "# tests 2" and
// "# pass  2" (two spaces), count lines of its own. Break: sign the row by
// its "tests" line, or give it no signature.
func TestMO1_ANodeRowReadsAnotherOutputOnlyWhereItSigned(t *testing.T) {
	tape := []byte("TAP version 13\n# tests 2\n# pass  2\n\n# ok\n")
	want(t, Classify("test", Wrapper, tape), "no_summary", Wrapper, nil)
	want(t, Classify("test", "npm", tape), "no_summary", "npm", nil)
	// Count lines with no duration line beside them, as a pipe may keep them.
	for _, program := range []string{"npm", "make", Wrapper} {
		want(t, Classify("test", program, []byte("# pass 0\n# fail 0\n")), "no_summary", program, nil)
	}
	// The same with the duration line, whole or integral.
	for _, duration := range []string{"# duration_ms 5.1\n", "# duration_ms 5\n"} {
		for _, program := range []string{"npm", "make", Wrapper} {
			want(t, Classify("test", program, []byte("# pass 0\n"+duration)), "empty_run", "node", nil)
		}
	}
	// A pass line of another runner outranks node's empty one, as in any output.
	want(t, Classify("test", "make", []byte("ok  \tpkg\t0.010s\n# pass 0\n# duration_ms 5.1\n")), "summary_pass", "go", nil)
	// A bats stream's "ok 1 - adds" is go's `^ok\s` without its signature.
	want(t, Classify("test", Wrapper, []byte("1..2\nok 1 - adds\nok 2 - subs\n")), "no_summary", Wrapper, nil)
}

// TestMO1_UnittestIsReadByItsVerdictLines: python -m unittest prints
// everything on stderr. The files are as it printed them, on this machine
// (darwin/arm64) in a project of two tests, from Python 3.9.6 (the system
// Python), 3.12.12 and 3.14.3: no test (3.9 prints "Ran 0 tests", a blank
// line and "OK" and exits 0; 3.12 prints "NO TESTS RAN" and exits 5), two that
// pass (exit 0), two that are skipped ("OK (skipped=2)", exit 0), and one that
// passes beside one that fails (exit 1). No test file's stream holds a verdict
// a pipe could read as a pass: unittest has no pass line, so a run that ran
// reads no_summary and stays masked behind a pipe, as it did before the row.
// Break: give the row a pass line ("^OK"), drop a pattern, or drop its
// signature.
func TestMO1_UnittestIsReadByItsVerdictLines(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"py39-empty.txt", "empty_run"}, {"py312-empty.txt", "empty_run"},
		{"py39-pass.txt", "no_summary"}, {"py314-skipped.txt", "no_summary"},
		{"py39-fail.txt", "summary_fail"}, {"py314-fail.txt", "summary_fail"},
	} {
		data := recorded(t, "unittest", tc.file)
		for _, program := range []string{"unittest", "make", Wrapper} {
			parser := "unittest"
			if program == "make" && tc.kind == "no_summary" {
				parser = "make"
			}
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, parser, nil)
			})
		}
	}
}

// TestMO1_ARanLineStandsAgainstAnEmptyOne: a line that says tests ran is no
// verdict (a count line a pipe kept without its FAILED), so it is no pass
// line; it still stands against an empty line anywhere in the output, as a
// pass line does, so a run that ran nothing beside one that ran says nothing
// of the whole. Break: drop the row's ran lines, count a zero as ran, or let
// an empty line outrank them.
func TestMO1_ARanLineStandsAgainstAnEmptyOne(t *testing.T) {
	empty39 := recorded(t, "unittest", "py39-empty.txt")
	empty312 := recorded(t, "unittest", "py312-empty.txt")
	pass39 := recorded(t, "unittest", "py39-pass.txt")
	fail39 := recorded(t, "unittest", "py39-fail.txt")
	for _, tc := range []struct {
		name   string
		output []byte
		kind   string
	}{
		{"a run that ran, then one that ran nothing", joined(pass39, empty39), "no_summary"},
		{"one that ran nothing, then a run that ran", joined(empty312, pass39), "no_summary"},
		{"two runs that ran nothing", joined(empty39, empty312), "empty_run"},
		{"a failure outranks a run that ran nothing", joined(empty39, fail39), "summary_fail"},
		{"no test", []byte("Ran 0 tests in 0.000s\n"), "empty_run"},
		{"one test", []byte("Ran 1 test in 0.000s\n"), "no_summary"},
		{"ten tests", []byte("Ran 10 tests in 1.5s\n"), "no_summary"},
		{"a count line alone is no pass", []byte("Ran 2 tests in 0.002s\n"), "no_summary"},
		{"no test, then one test", []byte("Ran 0 tests in 0.000s\nRan 1 test in 0.000s\n"), "no_summary"},
		{"no test, then ten", []byte("Ran 0 tests in 0.000s\nRan 10 tests in 1.5s\n"), "no_summary"},
		{"NO TESTS RAN alone", []byte("NO TESTS RAN\n"), "empty_run"},
		{"NO TESTS RAN inside a log line", []byte("log: NO TESTS RAN yet\n"), "no_summary"},
		{"more after the zero count", []byte("Ran 0 tests in 0.000s and more\n"), "no_summary"},
		{"FAILED inside a log line", []byte("log: the build FAILED (twice) earlier\n"), "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "unittest", tc.output), tc.kind, "unittest", nil)
		})
	}
	// The same through a wrapper, and beside another runner's pass line.
	want(t, Classify("test", Wrapper, joined(pass39, empty39)), "no_summary", "unittest", nil)
	want(t, Classify("test", Wrapper, joined(empty39, empty312)), "empty_run", "unittest", nil)
	want(t, Classify("test", "make", joined([]byte("ok  \tpkg\t0.010s\n"), empty39)), "summary_pass", "go", nil)
}
