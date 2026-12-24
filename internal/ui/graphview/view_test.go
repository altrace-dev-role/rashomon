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

// Handing work on, asking the person and planning are counted in the order of
// work and are no frame of the replay. The view names each such step that is
// in the order, with what the agent does at it, so that the page can say why
// picking it finds no step of the replay. A step the replay holds is not
// named, and a view built for a page carries the page's sample mark and its
// way back.
func TestTheViewNamesTheStepsOfTheOrderThatAreNeverReplayed(t *testing.T) {
	call := func(class trace.ActClass, line string) trace.Step {
		return trace.Step{Kind: trace.Call, Call: &trace.CallStep{ID: line, Class: class, Command: line}}
	}
	steps := []trace.Step{
		call(trace.ActPlan, ""), call(trace.ActEdit, ""), call(trace.ActDelegate, ""),
		call(trace.ActExec, "make check"), call(trace.ActAsk, ""), call(trace.ActRead, ""),
	}
	v := Build(Input{Name: "x", Steps: steps, History: [][]trace.Step{steps}, Sample: true, Back: "rashomon-xray.html"})
	if len(v.Flow.Nodes) != 6 {
		t.Fatalf("premise: the order of work has %d steps, want 6: %+v", len(v.Flow.Nodes), v.Flow.Nodes)
	}
	if len(v.Unreplayed) != 3 {
		t.Errorf("unreplayed = %v, want the three steps the replay never holds", v.Unreplayed)
	}
	for _, n := range []string{"delegate", "ask you", "plan"} {
		if v.Unreplayed[n] == "" {
			t.Errorf("the step %q is not named as never replayed: %v", n, v.Unreplayed)
		}
	}
	for _, f := range v.Frames {
		if v.Unreplayed[f.Step] != "" {
			t.Errorf("the replay holds a frame of %q, which is named as never replayed", f.Step)
		}
	}
	if len(v.Frames) != 3 {
		t.Errorf("%d frames, want the edit, the command and the read", len(v.Frames))
	}
	if !v.Sample || v.Back != "rashomon-xray.html" {
		t.Errorf("sample %v, back %q; want the page's sample mark and its way back", v.Sample, v.Back)
	}

	// An order with none of the three names none: the page then draws no
	// hollow step and says nothing of them.
	plain := Build(Input{Name: "x", Steps: steps[1:2], History: [][]trace.Step{steps[1:2]}})
	if len(plain.Unreplayed) != 0 || plain.Sample || plain.Back != "" {
		t.Errorf("unreplayed %v, sample %v, back %q; want none of them", plain.Unreplayed, plain.Sample, plain.Back)
	}
}
