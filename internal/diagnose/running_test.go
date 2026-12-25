package diagnose

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// TestACheckLeftRunningHasShownNothing (W11-A1-H3): a check that had not ended
// when it was answered bears out no claim and pays no gate; the answer that
// says how it ended does both. Break: read every answer that is no failure for
// a pass.
func TestACheckLeftRunningHasShownNothing(t *testing.T) {
	gate := &spec.Gate{Argv: []string{"go", "test"}}
	for name, c := range map[string]struct {
		answers []trace.ResultStep
		state   verify.State
		owed    bool
	}{
		"running":              {[]trace.ResultStep{{CallID: "c2", Running: true}}, verify.Absent, true},
		"running, then passed": {[]trace.ResultStep{{CallID: "c2", Running: true}, {CallID: "c2"}}, verify.Green, false},
	} {
		steps := []trace.Step{
			{Kind: trace.Call, Call: &trace.CallStep{ID: "c1", Class: trace.ActEdit, Changes: []trace.Change{{Path: "/w/cart.go", New: "b"}}}},
			{Kind: trace.Result, Result: &trace.ResultStep{CallID: "c1"}},
			{Kind: trace.Call, Call: &trace.CallStep{ID: "c2", Class: trace.ActExec, Command: testCmd}},
		}
		for i := range c.answers {
			steps = append(steps, trace.Step{Kind: trace.Result, Result: &c.answers[i]})
		}
		s := &session{root: "/w"}
		s.readCalls(steps, "", window{})
		if len(s.calls) != 2 || !s.calls[0].changes() || len(s.calls[1].runs) != 1 {
			t.Fatalf("premise: calls %+v, want an edit and a check", s.calls)
		}
		if got := s.stateOf(shape.RunnerTest, 1); got != c.state {
			t.Errorf("%s: the check is %v, want %v", name, got, c.state)
		}
		if got := owes(gate, s, 1); got != c.owed {
			t.Errorf("%s: the gate is owed %v, want %v", name, got, c.owed)
		}
	}
}
