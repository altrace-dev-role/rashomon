package gateout

// mix test prints ExUnit's summary, a time line and then a count line: "Finished
// in 0.04 seconds (0.00s async, 0.04s sync)" and "1 doctest, 5 tests, 0
// failures". An umbrella project runs each app in turn and prints one summary for
// each, with nothing for the whole run, so the row is per-unit (table.perUnit),
// and a tail's pass is one app's. The lines are from memory, not recorded.
//
// The count line names each kind of test with its count, the kinds in name order
// (doctest, property, test), then the failures, then, where there are any, ",
// 2 excluded", ", 1 invalid" and ", 3 skipped" in that order. An excluded and a
// skipped test are in the kind's count, so a pass is read by its numbers (tally):
// the last kind's count is the tests, and a run whose every test was excluded or
// skipped is an empty run. With more kinds than one the count read is smaller
// than the run's, which errs toward no pass. An invalid test is one whose
// setup_all failed: the line says "0 failures" beside it and the run failed, so a
// line that counts one is no pass, and it is read as nothing.
//
// A run of no test prints "0 failures" alone, and mix prints "There are no tests
// to run" where no file matched. The failing line is open-ended, since what
// follows the count is any of the three words. Only the time line and the line
// ExUnit opens a run with sign the row: RSpec prints a count line of the same
// form.
const (
	mixKinds = `^(?:\d+ [a-z]+, )`
	mixTally = mixKinds + `*(\d+) [a-z]+, 0 failures(?:, (\d+) excluded)?(?:, (\d+) skipped)?$`
	mixFail  = mixKinds + `+[1-9]\d* failures?`
	mixZero  = `^0 failures$`
	mixNone  = `^There are no tests to run$`
	mixTime  = `^Finished in \d+(?:\.\d+)? seconds \(\d+(?:\.\d+)?s async, \d+(?:\.\d+)?s sync\)$`
	mixSeed  = `^Running ExUnit with seed: \d+, max_cases: \d+$`
)
