package gateout

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// TestStatedMS_EachRunnersOwnLine: the line each runner ends its run with
// states the run's time, in whole milliseconds, whichever unit it prints. The
// lines are as recorded under testdata, with other numbers, but jest's, bun's
// and the minutes and hours of gradle's and Maven's, which are from memory. Break: read ms as seconds, or drop a row's line.
func TestStatedMS_EachRunnersOwnLine(t *testing.T) {
	for _, c := range []struct {
		parser, line string
		want         int64
	}{
		{"go", "ok  \texample.com/a\t1.234s", 1234},
		{"pytest", "2 passed in 0.05s", 50},
		{"pytest", "==== 1 failed, 2 passed in 61.50s (0:01:01) ====", 61500},
		{"cargo", "test result: ok. 2 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 12.34s", 12340},
		{"cargo", "test result: FAILED. 1 passed; 1 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.07s", 70},
		{"unittest", "Ran 1 test in 0.002s", 2},
		{"unittest", "Ran 20 tests in 3s", 3000},
		{"ctest", "Total Test time (real) =   0.01 sec", 10},
		{"ctest", "Total Test time (real) = 125.40 sec", 125400},
		{"pest", "  Duration: 0.20s", 200},
		{"pest", "  \x1b[90mDuration:\x1b[39m \x1b[39m1.53s\x1b[39m", 1530},
		{"jest", "Time:        0.512 s", 512},
		{"jest", "Time:        512 ms", 512},
		{"jest", "Time:        4.2 s, estimated 6 s", 4200},
		{"vitest", "   Duration  184ms (transform 9ms, setup 0ms, collect 2ms, tests 1ms, environment 0ms, prepare 45ms)", 184},
		{"vitest", "   Duration  1.52s (transform 9ms, tests 7.10s)", 1520},
		{"vitest", "   Duration  2.00s", 2000},
		{"node", "# duration_ms 48.506234", 48},
		{"node", "\u2139 duration_ms 1200", 1200},
		{"swift", "\t Executed 2 tests, with 0 failures (0 unexpected) in 0.002 (0.004) seconds", 2},
		{"swift", "\t Executed 3 tests, with 1 test skipped and 2 failures (1 unexpected) in 7.5 (7.6) seconds", 7500},
		{"bun", "Ran 2 tests across 1 file. [15.70ms]", 15},
		{"bun", "Ran 40 tests across 12 files. [3.25s]", 3250},
		{"pest", `{"tool":"pest","result":"passed","tests":2,"passed":2,"assertions":2,"duration_ms":356}`, 356},
		{"pest", `{"tool":"phpunit","result":"failed","tests":2,"passed":1,"assertions":2,"duration_ms": 3,"failed":1}`, 3},
		{"gradle", "BUILD SUCCESSFUL in 1s", 1000},
		{"gradle", "BUILD SUCCESSFUL in 626ms", 626},
		{"gradle", "BUILD FAILED in 1m 5s", 65000},
		{"gradle", "BUILD SUCCESSFUL in 1h 2m 3s", 3723000},
		{"mvn", "[INFO] Total time:  1.740 s", 1740},
		{"mvn", "[INFO] Total time:  01:05 min", 65000},
		{"mvn", "[INFO] Total time:  01:02 h", 3720000},
		{"mvn", "[INFO] Total time:  2.500 s (Wall Clock)", 2500},
		{"gradle", "BUILD SUCCESSFUL in 9999999999999999h 0m 1s", math.MaxInt64},
		{"cargo", "test result: ok. 1 passed; 0 failed; finished in 99999999999999999999s", math.MaxInt64},
		{"node", "# duration_ms 99999999999999999999.5", math.MaxInt64},
	} {
		if got := StatedMS(c.parser, []byte("before\n"+c.line+"\nafter\n")); got != c.want {
			t.Errorf("StatedMS(%s, %q) = %d, want %d", c.parser, c.line, got, c.want)
		}
	}
}

// TestStatedMS_AnotherLineStatesNone: a line that only looks like the runner's
// own, one of another runner, and a row with no stated line state no time.
// Break: match a line by a part of it.
func TestStatedMS_AnotherLineStatesNone(t *testing.T) {
	for _, c := range []struct{ parser, line string }{
		{"cargo", "    Finished `test` profile [unoptimized] target(s) in 9.12s"},
		{"cargo", "job finished in 9.12s"},
		{"unittest", "Ran 2 tests in 0.002s and more"},
		{"unittest", "Ran 2 tests in 5 minutes"},
		{"ctest", "1/2 Test #1: a ................   Passed    9.00 sec"},
		{"pest", "Duration: 9.00s"},
		{"jest", "Time: a long 9 s"},
		{"jest", "  \u2713 adds (9 ms)"},
		{"vitest", " \u2713 a.test.js (2 tests) 9ms"},
		{"node", "  duration_ms: 9.1328"},
		{"node", "# duration_ms"},
		{"swift", "Test Case 'A.test_a' passed (9.0 seconds)"},
		{"bun", "(pass) adds [9.12ms]"},
		{"go", "test result: ok. 2 passed; 0 failed; finished in 9.00s"},
		{"mvn", "Total time:  9.000 s"},
		{"mvn", "[INFO] Total time:  9.000 s and more"},
		{"gradle", "BUILD SUCCESSFUL in 9s and more"},
		{"gradle", "[INFO] Total time:  9.000 s"},
		{"pest", `{"tool":"pest","result":"passed","duration_ms":9}`},
		{"pest", `{"tool":"other","result":"passed","tests":2,"passed":2,"assertions":2,"duration_ms":9}`},
		{"make", "ok  \texample.com/a\t9.000s"},
		{"", "2 passed in 9.05s"},
	} {
		if got := StatedMS(c.parser, []byte(c.line+"\n")); got != 0 {
			t.Errorf("StatedMS(%s, %q) = %d, want 0", c.parser, c.line, got)
		}
	}
}

// TestStatedMS_TheRecordedRuns: the time is read in a recorded run's whole
// output, colour codes and all, and is the largest where a run prints more
// than one.
func TestStatedMS_TheRecordedRuns(t *testing.T) {
	for _, c := range []struct {
		parser, file string
		want         int64
	}{
		{"unittest", "unittest/py39-fail.txt", 2},
		{"ctest", "ctest/pass.txt", 10},
		{"pest", "pest/pest3-pass.txt", 200},
		{"pest", "pest/pest4-pass.txt", 220},
		{"pest", "pest/artisan-fail.txt", 220},
		{"vitest", "wr1/vitest-pass.stdout", 184},
		{"vitest", "wr1/vitest-fail.stdout", 164},
		{"node", "node/tap-pass.txt", 48},
		{"node", "node/spec-fail.txt", 69},
		{"swift", "swift/pass.txt", 2},
		{"swift", "swift/fail.txt", 1},
		{"pest", "pest/pest-agent-par.txt", 356},
		{"pest", "pest/pest-agent-fail.txt", 6},
		{"gradle", "gradle/pass.txt", 1000},
		{"gradle", "gradle/no-tests.txt", 626},
		{"mvn", "maven/pass.txt", 1795},
	} {
		text, err := os.ReadFile(filepath.Join("testdata", filepath.FromSlash(c.file)))
		if err != nil {
			t.Fatal(err)
		}
		if got := StatedMS(c.parser, text); got != c.want {
			t.Errorf("StatedMS(%s, %s) = %d, want %d", c.parser, c.file, got, c.want)
		}
	}
}

// TestClassifyStated_AFailingLineWithNoTimeIsSaid: a failing line that states
// its own time gives FailLeast, and one whose runner prints the time on
// another line gives FailUntimed, so the hook never refuses that output as an
// older run's. Break: take the run's time for the failing line's.
func TestClassifyStated_AFailingLineWithNoTimeIsSaid(t *testing.T) {
	const cargoFail = "test result: FAILED. 1 passed; 1 failed; 0 ignored; 0 measured; 0 filtered out; finished in 2.50s\n"
	for _, c := range []struct {
		name, program, text string
		untimed             bool
		least, most         int64
	}{
		{"cargo's result line", "cargo", cargoFail, false, 2500, 2500},
		{"the smaller of cargo's two", "cargo", cargoFail + "test result: FAILED. 0 passed; 1 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.40s\n", false, 400, 2500},
		{"cargo's last word", "cargo", cargoFail + "error: test failed, to rerun pass `--lib`\n", true, 2500, 2500},
		{"swift's count", "swift", "\t Executed 2 tests, with 1 failure (0 unexpected) in 3.0 (3.1) seconds\n", false, 3000, 3000},
		{"vitest's count", "vitest", "      Tests  1 failed | 1 passed (2)\n   Duration  1.50s\n", true, 0, 1500},
		{"unittest's verdict", "unittest", "Ran 2 tests in 4.000s\n\nFAILED (failures=1)\n", true, 0, 4000},
		{"node's count", "node", "# fail 1\n# duration_ms 900.5\n", true, 0, 900},
		{"pest's JSON line", "pest", `{"tool":"pest","result":"failed","tests":2,"passed":1,"assertions":2,"duration_ms":6,"failed":1,"failures":[]}` + "\n", false, 6, 6},
	} {
		out, facts := ClassifyStated("test", c.program, []byte(c.text))
		if out.Kind != "summary_fail" || out.Parser != c.program {
			t.Errorf("%s: read %q by %q, want summary_fail by %s", c.name, out.Kind, out.Parser, c.program)
		}
		if !facts.Failing || facts.FailUntimed != c.untimed || facts.FailLeast != c.least || facts.Most != c.most {
			t.Errorf("%s: Failing %v FailUntimed %v FailLeast %d Most %d, want true %v %d %d",
				c.name, facts.Failing, facts.FailUntimed, facts.FailLeast, facts.Most, c.untimed, c.least, c.most)
		}
	}
}

// TestStatedSources_EveryWordHasALine: every row statedWords names is a runner
// row with a stated line that captures a time, so a word added with no line
// fails here and not as a time silently unread. Break: add a word alone.
func TestStatedSources_EveryWordHasALine(t *testing.T) {
	for slot, word := range statedWords {
		if !Runner(word) {
			t.Errorf("%s is no runner row's word", word)
		}
		lines := statedFor(word)
		if len(lines) == 0 {
			t.Errorf("%s has no stated line", word)
		}
		for _, l := range lines {
			if l.sec < 0 || l.frac < 0 {
				t.Errorf("%s's line %s captures no time", word, l.re)
			}
		}
		if (slot < 2) != (statedSources[slot] == "") {
			t.Errorf("%s at slot %d: source %q; the first two rows are statedTables' own", word, slot, statedSources[slot])
		}
	}
}
