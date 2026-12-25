package episode

import (
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestDetect_ARunningCommandHasNotPassed (W11-A1-H3): an answer written while
// the command ran is no verdict. It resolves no failure and begins no
// regression, what it printed is no passing output, and the answer that follows
// it is the one the act ended with. Break: take every answer that did not fail
// for a pass, or keep the first answer whatever it says.
func TestDetect_ARunningCommandHasNotPassed(t *testing.T) {
	run := func(s *session_, answers ...trace.ResultStep) {
		id := s.call(trace.CallStep{Tool: "shell", Class: trace.ActExec, Command: "tool run widgets"})
		for _, r := range answers {
			s.result(id, r)
		}
	}
	running := trace.ResultStep{Running: true, Output: boom}
	failed, passed := trace.ResultStep{Failed: true, Output: boom}, trace.ResultStep{Output: "all widgets ran"}
	failures := func(s *session_) []Episode { return only(t, Detect(s.steps, Options{}), ActFailure) }

	s := newSession("/w")
	run(s, failed)
	run(s, running)
	for _, e := range failures(s) {
		if e.Resolution != nil {
			t.Errorf("a command still running resolved the failure: %+v", e.Resolution)
		}
	}

	s = newSession("/w")
	run(s, failed)
	run(s, running, passed)
	if es := failures(s); len(es) != 1 || es[0].Resolution == nil {
		t.Errorf("running and then passed: %+v, want the failure resolved", es)
	}

	s = newSession("/w")
	run(s, running, failed)
	run(s, passed)
	if es := failures(s); len(es) != 1 || es[0].Resolution == nil {
		t.Errorf("running and then failed: %+v, want the failure that the last answer is", es)
	}

	s = newSession("/w")
	run(s, passed, failed)
	run(s, passed) // or a failure would be no episode yet
	if es := failures(s); len(es) != 0 {
		t.Errorf("an answer after the act ended changed how: %+v", es)
	}

	s = newSession("/w")
	run(s, running)
	b := Baseline{}
	b.Learn(s.steps, "/w")
	if len(b) != 0 {
		t.Errorf("the baseline learned from a command still running: %v", b)
	}
}
