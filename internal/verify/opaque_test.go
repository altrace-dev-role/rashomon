package verify

import (
	"slices"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestVS2d_AnOpaqueCallIsNoEdit: `python gen.py` after a passing go test takes
// the pass away, since it may have written, and is still no edit: the turn
// counts no possible write of it, and no done window opens at it. A line that
// says it writes (may_write) is both. Break: count every unnamed write as an
// edit, or read an opaque call as writing nothing.
func TestVS2d_AnOpaqueCallIsNoEdit(t *testing.T) {
	for _, c := range []struct {
		name     string
		mayWrite bool
		edits    int
	}{
		{"an opaque program", false, 0},
		{"control: a line that may write", true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := runOf(t, gateCall(1, "go-test", store.ExecOK),
				call{seq: 2, tool: "Bash", prog: "python", class: shape.VerbExecute, outcome: store.ExecOK, mayWrite: c.mayWrite})
			ranIn(r, "/repo", "")
			script := &r.Declarations[1]
			script.WrittenPathsComplete = ptr(false)

			v := scStop(inPrompt(r, "p1"), "p1", "The fix is done.", "/repo", nil)
			if v.Summary.Row != RowUnnamedWrite || v.Turn.UnnamedWriteCall != script.Seq {
				t.Errorf("row %s by call %d, want %s by call %d", v.Summary.Row, v.Turn.UnnamedWriteCall, RowUnnamedWrite, script.Seq)
			}
			if v.Turn.PossibleWrites != c.edits {
				t.Errorf("%d possible writes in the turn, want %d", v.Turn.PossibleWrites, c.edits)
			}

			cl := classified{}
			cl.runs, cl.writes, cl.unnamed, _ = classify(r)
			if !slices.Contains(cl.unnamed, script.Seq) {
				t.Fatalf("premise: unnamed %v holds no call %d", cl.unnamed, script.Seq)
			}
			seq, _ := lastPossible(r, cl, lastSeqOf(r), nil)
			if (seq == script.Seq) != (c.edits == 1) {
				t.Errorf("the last possible edit is %d, want it at the script %t", seq, c.edits == 1)
			}
		})
	}
}
