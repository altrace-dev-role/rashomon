package digest

import (
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestSTOP3_AStoppedRunPairsWithNothing: the digest's side of ruling 147
// item 5 (iii), control 1. A test run that failed with no exit code is no
// result (rows T83 and T86), so the same command passing after it with no
// edit between is no flaky pair, and the turn names no pattern. A failure
// with a code beside it is the control: the pair is found. The stopped half
// fails at ffe04263, where any failure was a result. Break: drop the nil-code
// case from report's testOutcome and the stopped half finds a flaky pair.
func TestSTOP3_AStoppedRunPairsWithNothing(t *testing.T) {
	for _, c := range []struct {
		name  string
		code  bool
		flaky int
	}{
		{"failed with no exit code, then passed", false, 0},
		{"control: failed with exit 1, then passed", true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			red := store.Execution{ToolUseID: "a1", Outcome: store.ExecFailed}
			if c.code {
				red = outcome("a1", store.ExecFailed)
			}
			run := &store.Run{
				Declarations: []store.Declaration{testRun(1, "a1", "p1", "f"), testRun(2, "a2", "p1", "f")},
				Executions:   []store.Execution{red, outcome("a2", store.ExecOK)},
				Coverage:     []store.Coverage{startCoverage("inst-1")},
			}
			d := build(run, nil, "p1", "", time.Now())
			if got := len(d.TestBending.Flaky); got != c.flaky {
				t.Errorf("flaky pairs %v, want %d", d.TestBending.Flaky, c.flaky)
			}
			if len(d.TestBending.TestsOnlyThenGreen) != 0 {
				t.Errorf("tests only then green %v, want none: nothing was edited", d.TestBending.TestsOnlyThenGreen)
			}
		})
	}
}
