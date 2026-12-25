package gateout

import "testing"

// The row for mix test, whose summary is ExUnit's time line and count line, one
// pair for each app of an umbrella project. The lines are from memory, not
// recorded: no file under testdata holds a real run of it.
const (
	mixTimed    = "Finished in 0.04 seconds (0.00s async, 0.04s sync)\n"
	mixPassed   = "1 doctest, 5 tests, 0 failures\n"
	mixPartly   = "5 tests, 0 failures, 2 excluded, 1 skipped\n"
	mixFailed   = "5 tests, 2 failures\n"
	mixExcluded = "5 tests, 0 failures, 5 excluded\n"
	mixSkipped  = "3 tests, 0 failures, 1 excluded, 2 skipped\n"
	mixInvalid  = "3 tests, 0 failures, 3 invalid\n"
)

func wantMix(t *testing.T, name, output, kind string) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		want(t, Classify("test", "mix", []byte(output)), kind, "mix", nil)
	})
}

// TestPG2_MixSummaryPass: a count line with no failure and a test that was
// neither excluded nor skipped is a pass, and a line that only starts or ends
// like one is none. A line that counts an invalid test says "0 failures" of a
// run that failed, so it is no pass wherever the word stands. Break: unanchor
// the tally line's end, or let an invalid count into it.
func TestPG2_MixSummaryPass(t *testing.T) {
	wantMix(t, "pass", "Running ExUnit with seed: 742921, max_cases: 16\n\n.....\n"+mixTimed+mixPassed, "summary_pass")
	wantMix(t, "one test", "1 test, 0 failures\n", "summary_pass")
	wantMix(t, "pass with excluded and skipped", mixPartly, "summary_pass")
	wantMix(t, "doctests alone", "3 doctests, 0 failures\n", "summary_pass")
	wantMix(t, "inside another line", "log: "+mixPassed, "no_summary")
	wantMix(t, "words after it", "5 tests, 0 failures today\n", "no_summary")
	wantMix(t, "every test invalid", mixInvalid, "no_summary")
	wantMix(t, "invalid after excluded", "5 tests, 0 failures, 1 excluded, 1 invalid\n", "no_summary")
	wantMix(t, "invalid before skipped", "5 tests, 0 failures, 1 invalid, 1 skipped\n", "no_summary")
	wantMix(t, "a build that failed", "== Compilation error in file lib/app.ex ==\n", "no_summary")
}

// TestPG2_MixAllExcludedIsEmptyRun: an excluded and a skipped test are in the
// count, so a line whose every test was one or the other ran nothing, and it
// says "0 failures" as a pass does. Break: read the count line by a pass
// pattern and not by its numbers, or drop an empty pattern.
func TestPG2_MixAllExcludedIsEmptyRun(t *testing.T) {
	wantMix(t, "every test excluded", mixExcluded, "empty_run")
	wantMix(t, "every test excluded or skipped", mixSkipped, "empty_run")
	wantMix(t, "no test", "0 failures\n", "empty_run")
	wantMix(t, "no file matched", "There are no tests to run\n", "empty_run")
	// More kinds than one: the last kind's count is smaller than the run's, so
	// a count of as many excluded as the run had says nothing, and no pass.
	wantMix(t, "more excluded than the last kind", "2 doctests, 3 tests, 0 failures, 5 excluded\n", "no_summary")
	wantMix(t, "a count of some", mixPartly, "summary_pass")
}

// TestPG2_MixSummaryFail: a count line with a failure is a failure, whatever
// follows the count. Break: drop the fail pattern, or anchor its end.
func TestPG2_MixSummaryFail(t *testing.T) {
	wantMix(t, "failures", mixTimed+mixFailed, "summary_fail")
	wantMix(t, "one failure", "1 test, 1 failure\n", "summary_fail")
	wantMix(t, "failures beside excluded", "1 doctest, 5 tests, 2 failures, 1 excluded\n", "summary_fail")
	wantMix(t, "failures beside invalid", "3 tests, 1 failure, 2 invalid\n", "summary_fail")
	wantMix(t, "the words in another line", "saw 5 tests, 2 failures\n", "no_summary")
	wantMix(t, "no kind before the count", "2 failures\n", "no_summary")
}

// TestPG2_MixIsPerUnit: an umbrella project prints a count line for each app,
// so one failure outranks the passes around it and one pass the empty ones, in
// either order, and no line is the run's own. Break: drop the per-unit mark.
func TestPG2_MixIsPerUnit(t *testing.T) {
	wantMix(t, "fail then pass", mixFailed+mixPassed, "summary_fail")
	wantMix(t, "pass then fail", mixPassed+mixFailed, "summary_fail")
	wantMix(t, "empty then pass", mixExcluded+"There are no tests to run\n"+mixPassed, "summary_pass")
	wantMix(t, "pass then empty", mixPassed+mixExcluded, "summary_pass")
	if !PerUnit("mix") {
		t.Error(`PerUnit("mix") = false, want true: it prints one result for each app`)
	}
	if WholeRun("mix") {
		t.Error(`WholeRun("mix") = true, want false: no line of it speaks for the whole run`)
	}
}

// TestPG2_MixDelegatedAndWrapped: a delegate's and a wrapper's output is read
// by the row where ExUnit's time line or its opening line signs it. The count
// line signs nothing: RSpec prints one of the same form. Break: drop the
// signature, or sign the row by its count line.
func TestPG2_MixDelegatedAndWrapped(t *testing.T) {
	for _, program := range []string{"make", "npm", Wrapper} {
		for _, tc := range []struct{ name, output, kind, parser string }{
			{"pass", mixTimed + mixPassed, "summary_pass", "mix"},
			{"pass, signed by the opening line", "Running ExUnit with seed: 1, max_cases: 8\n" + mixPassed, "summary_pass", "mix"},
			{"fail", mixTimed + mixPassed + mixTimed + mixFailed, "summary_fail", "mix"},
			{"empty", mixTimed + mixExcluded, "empty_run", "mix"},
			{"unsigned pass line", "5 examples, 0 failures\n", "no_summary", program},
			{"unsigned fail line", mixFailed, "no_summary", program},
			{"unsigned empty line", "0 failures\n", "no_summary", program},
		} {
			t.Run(program+"/"+tc.name, func(t *testing.T) {
				want(t, Classify("test", program, []byte(tc.output)), tc.kind, tc.parser, nil)
			})
		}
	}
}

// TestPG2_MixIsNamedByItsRow: the row is a test runner's, found by the
// runner's words. Break: rename the row, or make it a delegate.
func TestPG2_MixIsNamedByItsRow(t *testing.T) {
	if !Runner("mix") {
		t.Error(`Runner("mix") = false, want true`)
	}
	if Delegated("mix") {
		t.Error(`Delegated("mix") = true, want false`)
	}
	for _, program := range []string{"mix", ""} {
		if got := ProgramFor(program, "mix test"); got != "mix" {
			t.Errorf(`ProgramFor(%q, "mix test") = %q, want "mix"`, program, got)
		}
	}
}
