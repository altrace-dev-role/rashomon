package gateout

import (
	"bytes"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// failingLines is one line for each fail pattern of each row a wrapper's
// output can be read by, in the order the row lists them.
var failingLines = map[string][]string{
	"go":       {"FAIL\tm\t0.004s", "FAIL"},
	"jest":     {"Tests:       1 failed, 3 passed, 4 total", "Test Suites: 1 failed, 1 passed, 2 total"},
	"vitest":   {"      Tests  1 failed | 2 passed (3)", " Test Files  1 failed | 1 passed (2)"},
	"pytest":   {"1 failed, 2 passed in 0.02s", "=== 1 error in 0.02s ===", "Fatal Python error: Segmentation fault", "Killed"},
	"cargo":    {"test result: FAILED. 1 passed; 1 failed; 0 ignored", "error: test failed, to rerun pass `--lib`", "error: 1 target failed:"},
	"unittest": {"FAILED (failures=1)"},
	"node":     {"# fail 1", "# cancelled 1"},
	"mvn": {"[ERROR] Tests run: 2, Failures: 1, Errors: 0, Skipped: 0", "[ERROR] Tests run: 2, Failures: 0, Errors: 1, Skipped: 0",
		"[ERROR] There are test failures.", "[ERROR] Failed to execute goal x: There are test failures."},
	"gradle": {"> Task :test FAILED", "2 tests completed, 1 failed", "> There were failing tests. See the report at: file:///r"},
	"ctest":  {"50% tests passed, 1 tests failed out of 2", "The following tests FAILED:", "Errors while running CTest"},
	"bun":    {" 1 fail", " 1 error"},
	"pest":   {"  Tests:    1 failed, 1 passed (2 assertions)", `{"tool":"pest","result":"failed","tests":2,`},
	"swift": {"\t Executed 2 tests, with 1 failure (0 unexpected) in 0.0 (0.0) seconds",
		"\u2718 Test run with 3 tests in 1 suite failed after 0.001 seconds with 1 issue.", "error: Exited with unexpected signal code 4"},
	"dotnet": {"Failed!  - Failed:     1, Passed:     1, Skipped:     0, Total:     2, Duration: 31 ms - Api.Tests.dll (net8.0)", "Test Run Aborted."},
	"mix":    {"1 doctest, 5 tests, 2 failures, 1 excluded"},
}

// TestFR31_EveryFailingLineHoldsANeedle: every fail pattern of every runner
// row has a line here that it matches, and the line holds a needle, so the
// raw scan hides no failing summary a row can read. A pattern added with no
// line here fails. A check runner's row (table.kind) is not held to it: no such
// row reads the call the scan is asked of, which is read as a test's. Break:
// drop a needle from failNeedles.
func TestFR31_EveryFailingLineHoldsANeedle(t *testing.T) {
	for _, row := range tables() {
		if row.delegate || row.kind != "" {
			continue
		}
		lines := failingLines[row.program]
		if len(lines) != len(row.fail) {
			t.Errorf("%s: %d failing lines for %d fail patterns: add a line for each", row.program, len(lines), len(row.fail))
			continue
		}
		for i, pattern := range row.fail {
			line := []byte(lines[i])
			if !pattern.Match(line) {
				t.Errorf("%s: %q does not match %s", row.program, line, pattern)
			}
			if !MayHoldFailure(line) {
				t.Errorf("%s: %q holds no needle", row.program, line)
			}
			// The pattern rests on the needle: with every needle gone the line
			// is no failure, so the pattern has no other form the scan misses.
			for _, needle := range failNeedles {
				line = bytes.ReplaceAll(line, needle, []byte("_"))
			}
			if pattern.Match(line) {
				t.Errorf("%s: %s matches %q, which holds no needle", row.program, pattern, line)
			}
		}
	}
	for _, needle := range failNeedles {
		held := false
		for _, lines := range failingLines {
			for _, line := range lines {
				rest := []byte(line)
				for _, other := range failNeedles {
					if !bytes.Equal(other, needle) {
						rest = bytes.ReplaceAll(rest, other, []byte("_"))
					}
				}
				held = held || bytes.Contains(rest, needle)
			}
		}
		if !held {
			t.Errorf("needle %q is held by no failing line alone: drop it", needle)
		}
	}
	if MayHoldFailure([]byte(`{"stdout":" M internal/store/store.go\n","stderr":""}`)) {
		t.Error("git status's output is said to hold a failure")
	}
}

// TestFR31_AFailingJestSignsAWrappersOutput: jest's count line of a failing
// run signs its row in a wrapper's output; a passing one signs nothing there,
// and npm test's passing jest reads as it did. Break: put the pattern in sig.
func TestFR31_AFailingJestSignsAWrappersOutput(t *testing.T) {
	const failed, passed = "Tests:       1 failed, 3 passed, 4 total\n", "Tests:       4 passed, 4 total\n"
	want(t, Classify("test", Wrapper, []byte(failed)), "summary_fail", "jest", nil)
	want(t, Classify("test", Wrapper, []byte(passed)), "no_summary", Wrapper, nil)
	want(t, Classify("test", "npm", []byte(passed)), "summary_pass", "jest", nil)
	want(t, Classify("test", "npm", []byte(failed)), "summary_fail", "jest", nil)
	for _, line := range []string{"Tests:       0 failed, 4 passed, 4 total\n", "Tests: 1 failed\n", "  Tests: 1 failed, 1 total\n"} {
		want(t, Classify("test", Wrapper, []byte(line)), "no_summary", Wrapper, nil)
	}
}

// TestFR31_OtherRunReadsOnlyWhatTheHookKeeps: a call is another run only from
// rules version 31 on, by a runner's failing summary, on a Bash line that is
// no gate run and no wrapper's.
func TestFR31_OtherRunReadsOnlyWhatTheHookKeeps(t *testing.T) {
	env, bash, digest := "env", "bash", "d"
	at := func(version int, kind, parser string) *store.Execution {
		x := &store.Execution{RulesVersion: version}
		x.GateOutput = &store.GateOutput{Kind: kind, Parser: parser}
		return x
	}
	line := func(tool string, program *string, class string) *store.Declaration {
		d := &store.Declaration{ToolName: tool}
		d.Shape.Program, d.Shape.VerbClass = program, class
		return d
	}
	execute := shape.VerbExecute
	for _, c := range []struct {
		name   string
		decl   *store.Declaration
		x      *store.Execution
		runner *string
		want   bool
	}{
		{"env go test, failing", line("Bash", &env, execute), at(31, "summary_fail", "go"), nil, true},
		{"a record at 30", line("Bash", &env, execute), at(30, "summary_fail", "go"), nil, false},
		{"a pass", line("Bash", &env, execute), at(31, "summary_pass", "go"), nil, false},
		{"a delegate's word", line("Bash", &env, execute), at(31, "summary_fail", "npm"), nil, false},
		{"no output kept", line("Bash", &env, execute), &store.Execution{RulesVersion: 31}, nil, false},
		{"a gate's run", line("Bash", &env, execute), at(31, "summary_fail", "go"), &digest, false},
		{"a test line", line("Bash", &env, shape.VerbTest), at(31, "summary_fail", "go"), nil, false},
		{"a wrapper's run", line("Bash", &bash, execute), at(31, "summary_fail", "go"), nil, false},
		{"another tool", line("Read", &env, execute), at(31, "summary_fail", "go"), nil, false},
	} {
		if got := OtherRun(c.decl, c.x, c.runner, nil); got != c.want {
			t.Errorf("%s: OtherRun = %v, want %v", c.name, got, c.want)
		}
	}
}
