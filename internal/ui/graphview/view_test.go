package graphview

import (
	"encoding/json"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// ran is one shell call as the adapter hands it over, and its result.
func ran(line string, background, failed bool) []trace.Step {
	input, err := json.Marshal(map[string]any{"command": line, "run_in_background": background})
	if err != nil {
		panic(err)
	}
	return []trace.Step{
		{Kind: trace.Call, Call: &trace.CallStep{ID: line, Tool: "Bash", Class: trace.ActExec, Input: input, Command: line}},
		{Kind: trace.Result, Result: &trace.ResultStep{CallID: line, Failed: failed}},
	}
}

// An exit status of 0 says something about an edit only when the command is one
// that tests, ran to its end, and its status is the test's.
func TestOnlyAPassingTestRunCountsAsAPassedTest(t *testing.T) {
	for name, c := range map[string]struct {
		steps []trace.Step
		want  bool
	}{
		"a test run":                   {ran("go test ./...", false, false), true},
		"a test run that failed":       {ran("go test ./...", false, true), false},
		"a listing":                    {ran("ls -la", false, false), false},
		"a status":                     {ran("git status", false, false), false},
		"a build":                      {ran("go build ./...", false, false), false},
		"a test whose status is piped": {ran("go test ./... | tail -5", false, false), false},
		"a test started in background": {ran("go test ./...", true, false), false},
		"a test with no result yet":    {ran("go test ./...", false, false)[:1], false},
	} {
		got := frames(c.steps, "/work/x", Deps{})
		if len(got) != 1 || got[0].Tested != c.want {
			t.Errorf("%s: frames %+v, want one with tested %v", name, got, c.want)
		}
	}
}
