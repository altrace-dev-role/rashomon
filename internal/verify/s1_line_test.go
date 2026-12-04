package verify

import (
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestS1_TheFlagAndTheLineGiveOneAnswer pins the flag against the line
// (ruling 185 item 3): over cases A to G and a clean control, each through
// EvaluateStop in turn p2 at project root /home, as the hook passes its
// cwd, the stored flag and the end line's row give one
// answer, except where the flag is false only for an earlier turn's cause
// that is not a red, in a repository the turn did not write in (card F2,
// rows T51 and T52): cases C and F. Case D, an earlier turn's edit in lib
// not run since, is no exception: S5 reads its row on the line, which leads
// (NotRunSinceEdit). In C and F the
// line reads verified and no row at /lib is a line row, so no clause names
// it. The line reads green where its row is verified, or findings with none
// counted ("0 record findings" beside a false flag is the defect of ledger
// B2058, case E). Case G is T13's shape: the start repository's inferred gate
// never ran and covers no write, and the turn edited and passed in lib; it
// owes nothing (owesNothing), so the flag is true beside the verified line, no
// exception (ruling 190 item 4, ledger B2064).
func TestS1_TheFlagAndTheLineGiveOneAnswer(t *testing.T) {
	lintAt := func(seq int64, root string) call {
		return call{seq: seq, tool: "Bash", prog: "tool", class: shape.VerbExecute, runner: "lint-a",
			kind: shape.RunnerLint, masked: shape.MaskedBuild, outcome: store.ExecOK,
			loc: "d:" + strings.TrimPrefix(root, "/")}
	}
	testAt := func(seq int64, outcome, root string) call {
		return inLoc(gateCall(seq, "go-test", outcome), "d:"+strings.TrimPrefix(root, "/"))
	}
	ok, failed := store.ExecOK, store.ExecFailed
	type row struct {
		name      string
		r         *store.Run
		required  map[string]bool // root to Required; each root holds one gate
		flag      bool
		line      Row
		unchecked string
		edited    int  // on the S1 row, every file the turn edited (FilesEdited)
		exception bool // the flag false for an earlier turn's cause, not a red, where the turn wrote nothing
		libOnLine bool // the row at /lib is a line row (S5, case D)
		inferred  *InferredGate
	}
	rows := []row{
		{name: "A counted row on the turn in lib, not green",
			r: inTurns(s1Placed(t, []string{"/home", "/home", "/lib"},
				edit(1, "a.go"), testAt(2, ok, "/home"), lintAt(3, "/lib")), "p2", "p2", "p2"),
			required: map[string]bool{"/home": true, "/lib": false}, flag: false, line: RowMasked},
		{name: "B an earlier turn's counted red in lib",
			r: inTurns(s1Placed(t, []string{"/lib", "/lib", "/home", "/home"},
				edit(1, "b.go"), testAt(2, failed, "/lib"), edit(3, "a.go"), testAt(4, ok, "/home")),
				"p1", "p1", "p2", "p2"),
			required: map[string]bool{"/home": true, "/lib": false}, flag: false, line: RowRed},
		{name: "C an earlier turn's masked row in lib",
			r: inTurns(s1Placed(t, []string{"/lib", "/lib", "/home", "/home"},
				edit(1, "b.go"), lintAt(2, "/lib"), edit(3, "a.go"), testAt(4, ok, "/home")),
				"p1", "p1", "p2", "p2"),
			required: map[string]bool{"/home": true, "/lib": false}, flag: false, line: RowVerified, exception: true},
		{name: "D an earlier turn's required row in lib left stale by an edit",
			r: inTurns(s1Placed(t, []string{"/lib", "/lib", "/home", "/home"},
				testAt(1, ok, "/lib"), edit(2, "b.go"), edit(3, "a.go"), testAt(4, ok, "/home")),
				"p1", "p1", "p2", "p2"),
			required: map[string]bool{"/home": true, "/lib": true}, flag: false, line: RowUnverified, libOnLine: true},
		{name: "E the turn wrote in lib where no row counts, no row off the turn",
			r: inTurns(s1Placed(t, []string{"/home", "/lib", "/home"},
				edit(1, "a.go"), edit(2, "b.go"), testAt(3, ok, "/home")), "p2", "p2", "p2"),
			required: map[string]bool{"/home": true}, flag: false, line: RowUnverified, unchecked: "/lib", edited: 2},
		{name: "E the turn wrote in lib where no row counts, a row off the turn in tools",
			r: inTurns(s1Placed(t, []string{"/tools", "/home", "/lib", "/home"},
				testAt(1, ok, "/tools"), edit(2, "a.go"), edit(3, "b.go"), testAt(4, ok, "/home")),
				"p1", "p2", "p2", "p2"),
			required: map[string]bool{"/home": true, "/tools": false}, flag: false, line: RowUnverified, unchecked: "/lib", edited: 2},
		{name: "E S1: the turn wrote only in lib, home's required row passing in it",
			r: inTurns(s1Placed(t, []string{"/lib", "/home"},
				edit(1, "b.go"), testAt(2, ok, "/home")), "p2", "p2"),
			required: map[string]bool{"/home": true}, flag: false, line: RowUnverified, unchecked: "/lib", edited: 1},
		{name: "E S1: the turn wrote only in lib, home's required row passed in an earlier turn",
			r: inTurns(s1Placed(t, []string{"/home", "/home", "/lib"},
				edit(1, "a.go"), testAt(2, ok, "/home"), edit(3, "b.go")), "p1", "p1", "p2"),
			required: map[string]bool{"/home": true}, flag: false, line: RowUnverified, unchecked: "/lib", edited: 1},
		{name: "F an earlier turn wrote in lib where no row counts",
			r: inTurns(s1Placed(t, []string{"/lib", "/home", "/home"},
				edit(1, "b.go"), edit(2, "a.go"), testAt(3, ok, "/home")), "p1", "p2", "p2"),
			required: map[string]bool{"/home": true}, flag: false, line: RowVerified, exception: true},
		{name: "G a required row off the turn that never ran and covers no write",
			r: inTurns(s1Placed(t, []string{"/lib", "/lib"},
				edit(1, "b.go"), testAt(2, ok, "/lib")), "p2", "p2"),
			inferred: &InferredGate{Argv: []string{"pytest"}},
			required: map[string]bool{"/lib": true}, flag: true, line: RowVerified},
		{name: "control: one repository, edited and tested in the turn",
			r: inTurns(s1Placed(t, []string{"/home", "/home"},
				edit(1, "a.go"), testAt(2, ok, "/home")), "p2", "p2"),
			required: map[string]bool{"/home": true}, flag: true, line: RowVerified},
	}
	for _, c := range rows {
		t.Run(c.name, func(t *testing.T) {
			pt := dgPoint(lastSeqOf(c.r))
			snap0 := EvaluateStop(c.r, nil, nil, pt, time.Time{}, StopInput{Key: dgKey, Root: "/home", Inferred: c.inferred}).Snap
			pins := map[string]bool{}
			for root, req := range c.required {
				pins[gateAtRoot(t, snap0, root)] = req
			}
			v := EvaluateStop(c.r, nil, nil, pt, time.Time{}, StopInput{Key: dgKey, Root: "/home", Required: pins, PromptID: "p2", Inferred: c.inferred})
			flag, s := v.Snap.RecordGreen, v.Summary
			root, has := s.Unchecked()
			t.Logf("flag %v row %s findings %d unchecked %q sentence %q", flag, s.Row, s.Findings, root, s.Sentence)
			if flag != c.flag || s.Row != c.line || root != c.unchecked {
				t.Errorf("flag %v row %s unchecked %q, want flag %v row %s unchecked %q",
					flag, s.Row, root, c.flag, c.line, c.unchecked)
			}
			if has != (c.unchecked != "") {
				t.Errorf("Unchecked() ok %v beside root %q", has, root)
			}
			if has && v.Turn.FilesEdited() != c.edited {
				t.Errorf("S1's row counts %d files edited, want %d (PathsWritten %d)", v.Turn.FilesEdited(), c.edited, v.Turn.PathsWritten)
			}
			lineGreen := s.Row == RowVerified || s.Row == RowFindings && s.Findings == 0
			if c.exception {
				if flag || !lineGreen {
					t.Errorf("exception case: flag %v, line green %v; want a false flag beside a green line", flag, lineGreen)
				}
				line := LineRows(v.Snap.Gates)
				for i := range v.Snap.Gates {
					if line[i] && v.Snap.Gates[i].root == "/lib" {
						t.Errorf("gate %s at /lib is a line row: the line would name it in a clause", v.Snap.Gates[i].Gate)
					}
				}
				return
			}
			if c.libOnLine {
				line, on := LineRows(v.Snap.Gates), false
				for i := range v.Snap.Gates {
					on = on || line[i] && v.Snap.Gates[i].root == "/lib"
				}
				if !on {
					t.Errorf("no row at /lib is a line row: S5 reads the edit not run since there")
				}
			}
			if flag != lineGreen {
				t.Errorf("two answers: flag %v, line green %v (row %s, findings %d)", flag, lineGreen, s.Row, s.Findings)
			}
		})
	}
}
