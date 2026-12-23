package gateout

import "testing"

// TestVS3a_AFailedFileFailsARunWhoseTestsPassed: jest and vitest count the
// tests that ran, and a file that did not load ran none, so every counted test
// may pass under a failed file. cargo prints ok for a target of no test. Each
// output is the form the runner prints. Break: read the test count alone, or
// cargo's ok with no count.
func TestVS3a_AFailedFileFailsARunWhoseTestsPassed(t *testing.T) {
	const cargoNone = "running 0 tests\n\ntest result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s\n"
	const cargoThree = "running 3 tests\n\ntest result: ok. 3 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s\n"
	for _, tc := range []struct{ name, program, output, kind string }{
		{"jest, a suite that did not load", "jest", "Test Suites: 1 failed, 1 passed, 2 total\nTests:       3 passed, 3 total\n", "summary_fail"},
		{"the same under a script", Wrapper, "Test Suites: 1 failed, 1 passed, 2 total\nTests:       3 passed, 3 total\n", "summary_fail"},
		{"jest, every suite", "jest", "Test Suites: 10 passed, 10 total\nTests:       30 passed, 30 total\n", "summary_pass"},
		{"jest, no test counted", "jest", "Test Suites: 0 of 1 total\nTests:       0 passed, 0 total\n", "no_summary"},
		{"vitest, a file that did not load", "vitest", " Test Files  1 failed | 1 passed (2)\n      Tests  2 passed (2)\n", "summary_fail"},
		{"vitest, every file", "vitest", " Test Files  10 passed (10)\n      Tests  20 passed (20)\n", "summary_pass"},
		{"cargo, no test in any target", "cargo", cargoNone + cargoNone, "empty_run"},
		{"cargo, doc tests with none after three", "cargo", cargoThree + cargoNone, "summary_pass"},
	} {
		if got := Classify("test", tc.program, []byte(tc.output)); got.Kind != tc.kind {
			t.Errorf("%s: %s (parser %q), want %s", tc.name, got.Kind, got.Parser, tc.kind)
		}
	}
}
