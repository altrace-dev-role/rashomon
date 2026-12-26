package graphview

import (
	"encoding/json"
	"testing"

	"github.com/altrace-ai/rashomon/internal/trace"
)

// printed is ran's steps with what the command printed.
func printed(line, output string) []trace.Step {
	steps := ran(line, false, false)
	steps[1].Result.Output = output
	return steps
}

const (
	goPass = "ok  \texample.com/shop/api\t0.012s\nok  \texample.com/shop/store\t0.340s\n"
	goFail = "--- FAIL: TestTotal (0.00s)\nFAIL\nFAIL\texample.com/shop/api\t0.012s\nFAIL\n"
	pyPass = "============================= 3 passed in 0.12s ==============================\n"
)

// A line that hides its test run's status still ran the tests, and what they
// printed says how they went. Nothing printed says nothing, and a pass is never
// taken from it.
func TestAHiddenStatusIsReadFromWhatTheRunPrinted(t *testing.T) {
	for name, c := range map[string]struct {
		steps []trace.Step
		want  bool
	}{
		"piped through tee, and it passed":        {printed("go test ./... | tee /tmp/test.log", goPass), true},
		"piped through tail hides earlier fails":  {printed("go test ./... | tail -5", goPass), false},
		"piped through grep hides earlier fails":  {printed("go test ./... | grep ok", goPass), false},
		"piped, and one package failed":           {printed("go test ./... 2>&1 | tail -5", goFail), false},
		"piped, a pass and a failure":             {printed("go test ./... | tail -5", goPass+goFail), false},
		"piped, and nothing was printed":          {printed("go test ./... | tail -5", ""), false},
		"piped, and it says nothing of the tests": {printed("go test ./... | tail -5", "done\n"), false},
		"its own status printed as 0":             {printed("go test ./... > log; echo $?", "0\n"), true},
		"its own status printed as 1":             {printed("go test ./... > log; echo $?", "1\n"), false},
		"pytest, piped":                           {printed("pytest -q | tail -3", pyPass), true},
		"a script that runs the tests":            {printed("./scripts/ci.sh", goPass), true},
		"a script that says no test ran":          {printed("./scripts/ci.sh", "all good\n"), false},
		"a script whose tests failed":             {printed("./scripts/ci.sh | tail", goFail), false},
		"a cut run of packages one by one":        {printed("timeout 60 go test ./... | tail -5", goPass), false},
		"an old log read back":                    {printed("cat test.log", goPass), false},
		"a build that prints the words of a pass": {printed("go build ./...", goPass), false},
		"a make target through tail hides fails":  {printed("make check | tail", goPass), false},
		"a make target that failed after them":    {printed("make check | tail", goPass+"make: *** [check] Error 1\n"), false},
	} {
		if got := ClassifyPassedTests(c.steps)[1]; got != c.want {
			t.Errorf("%s: passed %v, want %v", name, got, c.want)
		}
	}
}

// A run that failed or had not ended is no pass, whatever its output says so
// far, and neither is one started in the background.
func TestAPassIsNotTakenFromARunThatFailedOrGoesOn(t *testing.T) {
	const line = "go test ./... | tee /tmp/test.log"
	if !ClassifyPassedTests(printed(line, goPass))[1] {
		t.Fatal("premise: the run that ended well does not pass")
	}
	failed, running, behind := printed(line, goPass), printed(line, goPass), ran(line, true, false)
	failed[1].Result.Failed, running[1].Result.Running, behind[1].Result.Output = true, true, goPass
	orphan := printed(line, goPass)[1:]
	for name, steps := range map[string][]trace.Step{"failed": failed, "running": running, "in the background": behind, "with no call": orphan} {
		if got := ClassifyPassedTests(steps); len(got) != 0 {
			t.Errorf("a run %s passes: %v", name, got)
		}
	}
}

// Every agent's shell call is read, whatever the agent names its tool and the
// tool's arguments.
func TestATestRunOfAnyAgentIsRead(t *testing.T) {
	steps := printed("go test ./...", goPass)
	steps[0].Call.Tool, steps[0].Call.Input = "run_command", json.RawMessage(`{"CommandLine":"go test ./..."}`)
	passed := ClassifyPassedTests(steps)
	if !passed[1] {
		t.Fatal("a passing run of an agent whose tool is run_command is not read")
	}
	if fs := frames(steps, "/w", Deps{}, passed); len(fs) != 1 || !fs[0].Tested {
		t.Errorf("frames %+v, want the one run marked as a passed test", fs)
	}
	steps[0].Call.Class = trace.ActRead
	if got := ClassifyPassedTests(steps); len(got) != 0 {
		t.Errorf("a call that runs no command passes: %v", got)
	}
}
