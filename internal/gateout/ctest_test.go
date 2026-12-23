package gateout

import (
	"fmt"
	"strings"
	"testing"
)

// The row for CTest. A run that ran no test (no test registered, every test
// disabled, every test skipped) reads empty_run, a run that failed reads
// summary_fail, and a run that ran tests reads summary_pass, each by the count
// line of the summary ctest prints for the run and, for a skipped test, by the
// block that follows it. Every file under testdata/ctest is a real run, recorded
// on a CI runner in a project of two tests, as the run's stdout followed by its
// stderr (the order a 2>&1 pipe kept them in the two runs that ended in tail -8,
// where the stdout lines come first), with the runner's home written ~. The
// files with no suffix are CMake 3.31.6, whose count line reads "100% tests
// passed, 0 tests failed out of 2", and those ending -cmake4 are CMake 4.4.3,
// whose count line reads "100% tests passed out of 2". The runs: no test
// registered (exit 0) and a filter that matches none (exit 0), the same with
// --no-tests=error (exit 8, CMake 3.31.6 only), two tests that pass (exit 0),
// every test skipped (exit 0), every test disabled (exit 0, the line on stderr),
// one test that passes beside one that is skipped (exit 0), one that passes
// beside one that fails (exit 8), and that failing run through tail -8 (exit 0,
// the count line cut off).

// TestMO1_CtestIsReadByItsCountLine: each file reads as the same kind by its
// own row, through npm and as a wrapper's output. Break: drop a count pattern,
// the skip list, the empty pattern, a fail pattern or the row's signature.
func TestMO1_CtestIsReadByItsCountLine(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"no-tests.txt", "empty_run"}, {"no-tests-filter.txt", "empty_run"}, {"no-tests-error.txt", "summary_fail"},
		{"pass.txt", "summary_pass"}, {"pass-cmake4.txt", "summary_pass"},
		{"all-skipped.txt", "empty_run"}, {"all-skipped-cmake4.txt", "empty_run"},
		{"all-disabled.txt", "empty_run"}, {"all-disabled-cmake4.txt", "empty_run"},
		{"pass-and-skip.txt", "summary_pass"}, {"pass-and-skip-cmake4.txt", "summary_pass"},
		{"fail.txt", "summary_fail"}, {"fail-cmake4.txt", "summary_fail"},
		{"fail-tail.txt", "summary_fail"}, {"fail-tail-cmake4.txt", "summary_fail"},
	} {
		data := recorded(t, "ctest", tc.file)
		for _, program := range []string{"ctest", "npm", Wrapper} {
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, "ctest", nil)
			})
		}
	}
}

// ctestRun is the output of one run of count tests with the given lines under
// "The following tests did not run:", as ctest prints it: the count line (the
// form of CMake 4.4.3), the time, and a block where there are lines. It is made
// here from the source and from memory, not recorded (the recorded runs are the
// files under testdata/ctest): the block is a tab, the index padded to three
// places, a dash, the test and its reason in brackets (ctestEntry).
func ctestRun(count int, block ...string) string {
	out := fmt.Sprintf("\n100%% tests passed out of %d\n\nTotal Test time (real) =   0.00 sec\n", count)
	if len(block) > 0 {
		out += "\nThe following tests did not run:\n" + strings.Join(block, "\n") + "\n"
	}
	return out
}

func ctestEntry(index int, name, reason string) string {
	return fmt.Sprintf("\t%3d - %s (%s)", index, name, reason)
}

// TestMO1_ACtestSkippedListSaysWhatDidNotRun: a count of as many skipped tests
// as were counted is an empty run, fewer is a pass, more says nothing, and only
// an entry that ends "(Skipped)" counts: a disabled test is listed in the block
// and is in no count (CMake's source, read, not run). The cases here are from
// the source and from memory, not recorded, except the shapes of the recorded
// files. Break: count every entry, read the block of the next run, let the
// block run on past a line that is no entry, or read a heading or an entry as
// anything but a whole line.
func TestMO1_ACtestSkippedListSaysWhatDidNotRun(t *testing.T) {
	skip := func(i int, name string) string { return ctestEntry(i, name, "Skipped") }
	off := func(i int, name string) string { return ctestEntry(i, name, "Disabled") }
	for _, tc := range []struct{ name, output, kind string }{
		{"as many skipped as counted", ctestRun(2, skip(1, "a"), skip(2, "b")), "empty_run"},
		{"fewer skipped than counted", ctestRun(2, skip(2, "b")), "summary_pass"},
		{"none listed", ctestRun(2), "summary_pass"},
		{"more skipped than counted", ctestRun(1, skip(1, "a"), skip(2, "b")), "no_summary"},
		{"a disabled test is none of the skipped", ctestRun(1, off(2, "d")), "summary_pass"},
		{"every counted test skipped beside a disabled one", ctestRun(2, skip(1, "a"), off(2, "d"), skip(3, "b")), "empty_run"},
		{"an entry of another reason is none of the skipped", ctestRun(1, ctestEntry(1, "a", "Not Run")), "summary_pass"},
		{"an index of one, two and three places", ctestRun(3, skip(7, "a"), skip(10, "b"), skip(100, "c")), "empty_run"},
		{"a label summary between the count and the heading",
			"\n100% tests passed out of 2\n\nLabel Time Summary:\nfast    =   0.00 sec*proc (2 tests)\n\nTotal Test time (real) =   0.00 sec\n\n" +
				"The following tests did not run:\n" + skip(1, "a") + "\n" + skip(2, "b") + "\n", "empty_run"},
		{"the block ends at a blank line", ctestRun(2, skip(1, "a")) + "\n" + skip(2, "b") + "\n", "summary_pass"},
		{"the block ends at a line with no tab", ctestRun(2, skip(1, "a"), "no entry", skip(2, "b")), "summary_pass"},
		{"a count takes the block of its own run", ctestRun(1) + ctestRun(1, skip(1, "a")), "summary_pass"},
		{"a heading before the count is no block of it", "\nThe following tests did not run:\n" + skip(1, "a") + "\n" + ctestRun(1), "summary_pass"},
		{"a heading that goes on is no heading", "\n100% tests passed out of 1\n\nThe following tests did not run: and more\n" + skip(1, "a") + "\n", "summary_pass"},
		{"an entry that goes on is no entry", ctestRun(1, skip(1, "a")+" and more"), "summary_pass"},
		{"the long form of the count", "100% tests passed, 0 tests failed out of 2\n\nThe following tests did not run:\n" + skip(1, "a") + "\n" + skip(2, "b") + "\n", "empty_run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "ctest", []byte(tc.output)), tc.kind, "ctest", nil)
		})
	}
}

// TestMO1_ACtestCountLineSaysWhatRan: the count line is read whole, a count of
// none or of more than nine digits says nothing, a failed count outranks every
// other line at any percent, and the lines a failing run leaves where a tail cut
// the count off are failures. "No tests were found!!!" is an empty line, but
// "Errors while running CTest" and a failed count outrank it (--no-tests=error
// prints both, exit 8), and a pass outranks it as it does any empty line. Not
// recorded, so from memory: a failed count at 99 percent for one test in a
// hundred, and the count line of a run with no failure and under 100 percent.
// Break: read "out of 0" as a pass, drop a fail pattern, or take the empty line
// over a failure.
func TestMO1_ACtestCountLineSaysWhatRan(t *testing.T) {
	for _, tc := range []struct{ name, output, kind string }{
		{"a count of none", "100% tests passed out of 0\n", "no_summary"},
		{"a count of nine digits", "100% tests passed out of 123456789\n", "summary_pass"},
		{"a count of ten digits", "100% tests passed out of 1234567890\n", "no_summary"},
		{"an indented count", "  100% tests passed out of 2\n", "no_summary"},
		{"a count that goes on", "100% tests passed out of 2 and more\n", "no_summary"},
		{"a percent under 100 with no failure", "50% tests passed, 0 tests failed out of 2\n", "no_summary"},
		{"a failed count", "50% tests passed, 1 tests failed out of 2\n", "summary_fail"},
		{"every test failed", "0% tests passed, 2 tests failed out of 2\n", "summary_fail"},
		{"one failure in a hundred", "99% tests passed, 1 tests failed out of 100\n", "summary_fail"},
		{"ten failures, a zero inside the count", "90% tests passed, 10 tests failed out of 100\n", "summary_fail"},
		{"the heading of the failed block alone", "\nThe following tests FAILED:\n" + ctestEntry(2, "bad", "Failed") + "\n", "summary_fail"},
		{"the error line alone", "Errors while running CTest\n", "summary_fail"},
		{"no tests found alone", "No tests were found!!!\n", "empty_run"},
		{"no tests found with the error line", "No tests were found!!!\nErrors while running CTest\n", "summary_fail"},
		{"no tests found beside a failed count", "No tests were found!!!\n50% tests passed, 1 tests failed out of 2\n", "summary_fail"},
		{"a pass outranks no tests found", "No tests were found!!!\n" + ctestRun(2), "summary_pass"},
		{"no tests found indented", "  No tests were found!!!\n", "no_summary"},
		{"no tests found that goes on", "No tests were found!!! and more\n", "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "ctest", []byte(tc.output)), tc.kind, "ctest", nil)
		})
	}
}

// TestMO1_ACtestRowReadsAnotherOutputOnlyWhereItSigned: in a delegate's or a
// wrapper's output the CTest row counts where its project line, its time line or
// a count line is, lines another runner does not print; "No tests were found!!!"
// alone signs nothing, and neither does a block entry or the heading of the
// failed block, which a tail may keep without the rest. The count line, as a pipe
// may keep it alone, signs the row. A project line or a time line alone signs the
// row and says nothing of the run. Break: sign the row by a line of the block or
// by the empty line, or give it no signature.
func TestMO1_ACtestRowReadsAnotherOutputOnlyWhereItSigned(t *testing.T) {
	for _, program := range []string{"npm", "make", Wrapper} {
		for _, text := range []string{
			"No tests were found!!!\n", "Errors while running CTest\n",
			"\nThe following tests FAILED:\n" + ctestEntry(2, "bad", "Failed") + "\n",
			"\nThe following tests did not run:\n" + ctestEntry(1, "a", "Skipped") + "\n",
		} {
			want(t, Classify("test", program, []byte(text)), "no_summary", program, nil)
		}
		// The count line, as a pipe may keep it alone, signs the row.
		want(t, Classify("test", program, []byte("100% tests passed out of 2\n")), "summary_pass", "ctest", nil)
		want(t, Classify("test", program, []byte("100% tests passed, 0 tests failed out of 2\n")), "summary_pass", "ctest", nil)
		want(t, Classify("test", program, []byte("50% tests passed, 1 tests failed out of 2\n")), "summary_fail", "ctest", nil)
		// With the project line in the output the row is signed and its empty line counts.
		want(t, Classify("test", program, []byte("Test project ~/b\nNo tests were found!!!\n")), "empty_run", "ctest", nil)
	}
	// A project line or a time line alone signs the row and says nothing of the run.
	for _, line := range []string{"Test project ~/b\n", "Total Test time (real) =   0.00 sec\n"} {
		want(t, Classify("test", "npm", []byte(line)), "no_summary", "npm", nil)
		want(t, Classify("test", Wrapper, []byte(line)), "no_summary", "ctest", nil)
	}
	// A pass line of another runner outranks CTest's empty one, as in any output.
	want(t, Classify("test", "make", []byte("Test project ~/b\nNo tests were found!!!\nok  \tpkg\t0.010s\n")), "summary_pass", "go", nil)
}
