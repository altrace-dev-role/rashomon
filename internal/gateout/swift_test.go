package gateout

import "testing"

// The row for swift test. It runs two libraries, XCTest and, from Swift 6,
// swift-testing after it, and each prints its own summary.
//
// Every file under testdata/swift is a real run of XCTest's own printer: the
// open-source library Linux's toolchains carry (swift-corelibs-xctest at
// swift-5.10.1-RELEASE), built on macOS and run by a test program, with the
// package and its directory renamed. They are not runs of swift test itself,
// which finds no XCTest on a Mac without Xcode. The exits: pass, skip, mix, none,
// filter and nomatch 0, fail and throw 1, crash a signal.
//
// swift-testing's line and SwiftPM's line for a crash are read from their source
// at Swift 6.2, not recorded. The line counts a disabled test among the tests of
// the run and does not say so, so it is never a pass here.

// TestSWT1_SwiftTestIsReadByItsTotal: each file reads as the same kind by its
// own row and as a wrapper's output. Every suite prints a count of its own, and
// only the one under "All tests" or "Selected tests" is the run's: the run that
// crashed after a suite passed says nothing. Break: read a suite's count as the
// run's, or drop the skipped count.
func TestSWT1_SwiftTestIsReadByItsTotal(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"pass", "summary_pass"}, {"mix", "summary_pass"}, {"filter", "summary_pass"},
		{"fail", "summary_fail"}, {"throw", "summary_fail"},
		{"skip", "empty_run"}, {"none", "empty_run"}, {"nomatch", "empty_run"},
		{"crash", "no_summary"},
	} {
		data := recorded(t, "swift", tc.file+".txt")
		for _, program := range []string{"swift", Wrapper} {
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, "swift", nil)
			})
		}
	}
}

// TestSWT1_ATotalNeedsItsHeading: the count is the run's only on the line after
// the heading of the whole run, passed. Apple's XCTest ends the heading with a
// full stop (from memory, not recorded). Break: look for the count past the
// next line, or read a heading that says failed.
func TestSWT1_ATotalNeedsItsHeading(t *testing.T) {
	const (
		all   = "Test Suite 'All tests' passed at 2026-12-22 18:48:17.614"
		count = "\t Executed 2 tests, with 0 failures (0 unexpected) in 0.002 (0.002) seconds\n"
	)
	for _, tc := range []struct{ name, output, kind string }{
		{"heading and count", all + "\n" + count, "summary_pass"},
		{"a full stop", all + ".\n" + count, "summary_pass"},
		{"the count alone", count, "no_summary"},
		{"the heading alone", all + "\n", "no_summary"},
		{"a line between them", all + "\nx\n" + count, "no_summary"},
		{"a suite's heading", "Test Suite 'AlphaTests' passed at 2026-12-22 18:48:17.614\n" + count, "no_summary"},
		{"a failed heading", "Test Suite 'All tests' failed at 2026-12-22 18:48:17.614\n" + count, "no_summary"},
		{"more skipped than run", all + "\n\t Executed 1 test, with 2 tests skipped and 0 failures (0 unexpected) in 0.0 (0.0) seconds\n", "no_summary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "swift", []byte(tc.output)), tc.kind, "swift", nil)
		})
	}
}

// TestSWT1_SwiftTestingSaysTestsRanAndWhichFailed: its line with a test in it
// stands against XCTest's empty total, which a package with no XCTest prints,
// and is no pass; with none it says nothing; and a failed one is a failure, as
// is SwiftPM's line for a run a signal ended. Break: read the line as a pass or
// not at all, or drop a fail pattern.
func TestSWT1_SwiftTestingSaysTestsRanAndWhichFailed(t *testing.T) {
	none, pass := string(recorded(t, "swift", "none.txt")), string(recorded(t, "swift", "pass.txt"))
	const (
		ran     = "\u2714 Test run with 3 tests in 1 suite passed after 0.001 seconds.\n"
		ranOld  = "\u2714 Test run with 1 test passed after 0.001 seconds.\n"
		zero    = "\u2714 Test run with 0 tests in 0 suites passed after 0.001 seconds.\n"
		failed  = "\u2718 Test run with 3 tests in 1 suite failed after 0.001 seconds with 1 issue.\n"
		crashed = "error: Exited with unexpected signal code 4\n"
	)
	for _, tc := range []struct{ name, output, kind string }{
		{"no XCTest, tests of its own", none + ran, "no_summary"},
		{"the form of Swift 6.0", none + ranOld, "no_summary"},
		{"no test in either", none + zero, "empty_run"},
		{"XCTest alone", pass + zero, "summary_pass"},
		{"both", pass + ran, "summary_pass"},
		{"XCTest passed and it failed", pass + failed, "summary_fail"},
		{"its line alone", ran, "no_summary"},
		{"its failure alone", failed, "summary_fail"},
		{"a crash", string(recorded(t, "swift", "crash.txt")) + crashed, "summary_fail"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want(t, Classify("test", "swift", []byte(tc.output)), tc.kind, "swift", nil)
			want(t, Classify("test", Wrapper, []byte(tc.output)), tc.kind, "swift", nil)
		})
	}
}
