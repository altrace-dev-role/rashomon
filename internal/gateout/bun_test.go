package gateout

import "testing"

// The rows for bun. bun test runs bun's own runner, which prints its summary on
// stderr: a count to a line, " 2 pass" and " 0 fail" always, " 1 skip", " 1
// todo" and " 1 error" where there is one, then "Ran 2 tests across 1 file.
// [15.00ms]". bun run runs a script of the package and is a delegate.
//
// The files under testdata/bun are NOT recorded runs: no bun was at hand, and
// they are written from memory of bun 1.3's reporter, as is bun run's failure
// line. Record real ones over them; a row that reads a real run wrong takes a
// new rules version.

// TestBUN1_BunTestIsReadByItsCounts: each file reads as the same kind by its
// own row, behind a delegate and as a wrapper's output. A file that did not
// load is a failure though every test that ran passed, and a run whose every
// test was skipped or is still to be written is an empty run. Break: read " 0
// fail" as a failure, drop the error count, or give the row no signature.
func TestBUN1_BunTestIsReadByItsCounts(t *testing.T) {
	for _, tc := range []struct{ file, kind string }{
		{"pass", "summary_pass"}, {"skip", "summary_pass"},
		{"fail", "summary_fail"}, {"error", "summary_fail"},
		{"empty", "empty_run"},
	} {
		data := recorded(t, "bun", tc.file+".txt")
		for _, program := range []string{"bun", "bun run", "npm", "make", Wrapper} {
			t.Run(program+"/"+tc.file, func(t *testing.T) {
				want(t, Classify("test", program, data), tc.kind, "bun", nil)
			})
		}
	}
}

// TestBUN1_ACountWithNoSummaryIsNoRun: a line another program prints that only
// looks like one of bun's counts reads nothing behind a delegate or a wrapper,
// which need the line that signs the row, and a count inside other text reads
// nothing anywhere. Break: sign the row by a count.
func TestBUN1_ACountWithNoSummaryIsNoRun(t *testing.T) {
	const counts = " 2 pass\n 1 fail\n"
	want(t, Classify("test", "npm", []byte(counts)), "no_summary", "npm", nil)
	want(t, Classify("test", Wrapper, []byte(counts)), "no_summary", Wrapper, nil)
	want(t, Classify("test", "bun", []byte("expected 2 pass\n1 fail to open\n10 failures\n")), "no_summary", "bun", nil)
	want(t, Classify("test", Wrapper, []byte("Ran 2 tests across 1 file. [15.00ms]\n")), "no_summary", "bun", nil)
}

// TestBUN1_BunRunReadsItsScriptsRunner: bun run's script may be any runner's,
// so its output is read by that runner's row, and bun run's own failure line is
// red whatever a step printed. Break: read bun run by bun test's row, and a
// failing vitest behind it says nothing.
func TestBUN1_BunRunReadsItsScriptsRunner(t *testing.T) {
	want(t, Classify("test", "bun run", recorded(t, "wr1", "vitest-fail.stdout")), "summary_fail", "vitest", nil)
	want(t, Classify("test", "bun run", recorded(t, "wr1", "vitest-pass.stdout")), "summary_pass", "vitest", nil)
	want(t, Classify("test", "bun run", []byte("$ tsc --noEmit\nerror: script \"test\" exited with code 2\n")), "summary_fail", "bun run", nil)
	want(t, Classify("test", "bun run", []byte("$ node scripts/check.js\nok\n")), "no_summary", "bun run", nil)
}
