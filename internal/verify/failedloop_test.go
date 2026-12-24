package verify

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// loopRun is a check run at the first and the last of three calls, with the
// digests and exit statuses given, and an edit or a listing between.
func loopRun(t *testing.T, program string, digests [2]string, first, last int, edit bool) *store.Run {
	t.Helper()
	outcome := func(exit int) string {
		if exit == 0 {
			return store.ExecOK
		}
		return store.ExecFailed
	}
	mid := call{seq: 2, tool: "Bash", prog: "ls", class: shape.VerbExecute, outcome: store.ExecOK}
	if edit {
		mid = call{seq: 2, tool: "Edit", class: shape.VerbWrite, paths: []string{"api/approved.txt"}, outcome: store.ExecOK}
	}
	r := runOf(t, call{seq: 1, tool: "Bash", prog: program, class: shape.VerbExecute, outcome: outcome(first)}, mid,
		call{seq: 3, tool: "Bash", prog: program, class: shape.VerbExecute, outcome: outcome(last)})
	for i, at := range []int{0, 2} {
		r.Declarations[at].Shape.Digest, r.Executions[at].ExecutedDigest = digests[i], digests[i]
		r.Executions[at].ExitCode = ptr([]int{first, last}[i])
	}
	return r
}

// TestFailedLoop pins when a second failure is told: the same check failed
// before it, a file was edited between, and both failures are the check's own.
// Break: drop any one of the three.
func TestFailedLoop(t *testing.T) {
	same, other := [2]string{"d1d1", "d1d1"}, [2]string{"d1d1", "d2d2"}
	for _, c := range []struct {
		name        string
		program     string
		digests     [2]string
		first, last int
		edit, told  bool
	}{
		{"failed, edited, failed", "python3", same, 1, 1, true, true},
		{"no edit between", "python3", same, 1, 1, false, false},
		{"passed before", "python3", same, 0, 1, true, false},
		{"passed now", "python3", same, 1, 0, true, false},
		{"another line of one interpreter", "python3", other, 1, 1, true, false},
		{"one script with other arguments", "check.sh", other, 1, 1, true, true},
		{"not found before", "python3", same, 127, 1, true, false},
		{"not runnable now", "python3", same, 1, 126, true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := loopRun(t, c.program, c.digests, c.first, c.last, c.edit)
			for i := range r.Declarations {
				r.Declarations[i].Launch = r.Declarations[i].ToolName == "Bash"
			}
			pt := Point{Seq: lastSeqOf(r)}
			got := FailedLoop(r, pt, r.Declarations[2].ToolUseID, "scripts/check.py")
			if (len(got) == 1) != c.told {
				t.Fatalf("%d findings, want one %t", len(got), c.told)
			}
			if !c.told {
				return
			}
			if err := got[0].Check(); err != nil {
				t.Fatal(err)
			}
			if got[0].MaxLevel != steer.LevelNudge || !strings.Contains(got[0].Message.Text(), "'scripts/check.py' failed at call") ||
				!strings.Contains(got[0].Message.Text(), "'api/approved.txt'") {
				t.Errorf("level %d, note %q", got[0].MaxLevel, got[0].Message.Text())
			}
			if rec := got[0].Record.Text(); rec == "" || strings.Contains(rec, "/") {
				t.Errorf("the record form %q is empty or holds a path", rec)
			}
		})
	}
}
