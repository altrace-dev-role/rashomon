package verify

import (
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestWR2_TheLastLaunchAfterTheLastEdit (issue 383, ask 4): on the no-gate
// row the view names the last shell or script launched after the last
// relevant edit, up to the point. An edit after the script takes it back,
// since what ran did not see that edit; an edit of a document does not. A
// program that launches nothing is none, and neither is any call on a row a
// gate stands in. Break: read no edit, read every edit, or stop at the first
// script.
func TestWR2_TheLastLaunchAfterTheLastEdit(t *testing.T) {
	script := func(seq int64) call {
		return call{seq: seq, tool: "Bash", prog: "bash", class: shape.VerbExecute, outcome: store.ExecOK, loc: "d:repo"}
	}
	plain := script(3)
	plain.prog = "date"
	for _, c := range []struct {
		name  string
		calls []call
		at    int64
		row   Row
		want  int64
	}{
		{"a script after the edit", []call{edit(1, "a.go"), script(3)}, 10, RowNoGate, 3},
		{"the last of two", []call{edit(1, "a.go"), script(3), script(5)}, 10, RowNoGate, 5},
		{"an edit after the script", []call{edit(1, "a.go"), script(3), edit(5, "b.go")}, 10, RowNoGate, 0},
		{"a document edited after the script", []call{edit(1, "a.go"), script(3), edit(5, "docs/a.md")}, 10, RowNoGate, 3},
		{"a script past the point", []call{edit(1, "a.go"), script(3), script(5)}, 4, RowNoGate, 3},
		{"a program that launches nothing", []call{edit(1, "a.go"), plain}, 10, RowNoGate, 0},
		{"a gate stands", []call{edit(1, "a.go"), script(3), gateCall(5, "go-test", store.ExecOK)}, 10, RowVerified, 0},
	} {
		v := EvaluateStop(inPrompt(runOf(t, c.calls...), "p1"), nil, nil, dgPoint(c.at), time.Time{}, StopInput{PromptID: "p1", Key: dgKey, ProjectKey: "/repo"})
		if v.Summary.Row != c.row || v.Launched != c.want {
			t.Errorf("%s: row %v, Launched %d; want %v, %d", c.name, v.Summary.Row, v.Launched, c.row, c.want)
		}
	}
}
