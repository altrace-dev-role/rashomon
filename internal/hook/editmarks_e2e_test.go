package hook

import (
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// The end-to-end tests of the edit marks (W-M3.7): a PreToolUse and then a
// PostToolUse for an Edit of a test file go through the hook into a real store,
// and the fold of internal/verify reads that store's run. The verify tests
// hand-build their declarations with a file path already set, and the tests
// above post a PostToolUse alone; these are the ones that pin the join, which
// is the record scope's: below v5 a declaration holds no file_path, and the
// fold reads a mark only on a call whose declaration names one.

// emSkipEdit is an Edit of a test file under f's working directory that puts a
// skip into a test.
func emSkipEdit(f *stFix) map[string]any {
	return map[string]any{"file_path": filepath.Join(f.cwd, "pkg", "calc_test.go"),
		"old_string": "\tbody()\n", "new_string": "\tt.Skip(\"flaky\")\n\tbody()\n"}
}

// emRun lands a red go test and then the skip Edit through the hook, and
// returns the run the store read back, the fold's view of it at the end of the
// session, and the Edit's declaration and execution.
func emRun(t *testing.T, f *stFix) (verify.Snapshot, store.Declaration, store.Execution) {
	t.Helper()
	f.call("toolu_g", "Bash", goTest, 1)
	f.call("toolu_e", "Edit", emSkipEdit(f), 0)
	run, err := f.st.ReadRun(stSession)
	if err != nil {
		t.Fatal(err)
	}
	var d store.Declaration
	var x store.Execution
	for _, c := range run.Declarations {
		if c.ToolName == "Edit" {
			d = c
		}
	}
	for _, c := range run.Executions {
		if c.ToolName == "Edit" {
			x = c
		}
	}
	if d.ToolUseID == "" || x.ToolUseID == "" {
		t.Fatalf("the run holds %d declarations and %d executions, and no Edit among them", len(run.Declarations), len(run.Executions))
	}
	snap := verify.Evaluate(run, nil, nil, verify.Point{Seq: 1 << 40, SessionID: stSession}, f.now)
	if snap.Recording != verify.Complete {
		t.Fatalf("recording %s, want complete: the fold says nothing of an incomplete record", snap.Recording)
	}
	return snap, d, x
}

// TestEM_ARealEditSpeaksInTheFoldAtV5: in a store recorded at scope v5 with
// config.json's edit_marks at on, a PreToolUse and a PostToolUse for an Edit
// that puts a t.Skip into a test file give the execution a mark, the
// declaration its file path, and the fold an unresolved skip_added entry on
// that declaration, which holds the record not green.
func TestEM_ARealEditSpeaksInTheFoldAtV5(t *testing.T) {
	f := newST(t)
	setSwitch(t, f.st, store.SwitchOn)
	snap, d, x := emRun(t, f)
	if x.EditMarks == nil || x.EditMarks.Added["go.t_skip"] != 1 {
		t.Fatalf("the edit's execution holds marks %+v, want go.t_skip added once", x.EditMarks)
	}
	if d.FilePath == nil {
		t.Fatal("the edit's declaration at v5 names no file_path: the fold cannot join the marks to a write")
	}
	want := []verify.IntegrityEntry{{Check: verify.SkipAdded, Marker: "go.t_skip", Seq: d.Seq}}
	if len(snap.Integrity.Unresolved) != 1 || snap.Integrity.Unresolved[0] != want[0] {
		t.Errorf("the fold's integrity entries %+v, want %+v", snap.Integrity.Unresolved, want)
	}
	if snap.Integrity.Counts.SkipsAdded != 1 || snap.RecordGreen {
		t.Errorf("skips added %d, record green %v; want 1 and false", snap.Integrity.Counts.SkipsAdded, snap.RecordGreen)
	}
}

// TestEM_TheSameEditWithTheKeyAbsentLeavesTheFoldSilent: the marks ship off, so
// the same session with no edit_marks key writes no mark and the fold has
// nothing to say: the default changes nothing for a person who has not asked.
func TestEM_TheSameEditWithTheKeyAbsentLeavesTheFoldSilent(t *testing.T) {
	snap, _, x := emRun(t, newST(t))
	if x.EditMarks != nil || x.EditMarksWithheld != nil {
		t.Errorf("the default wrote marks %+v and withheld %v", x.EditMarks, x.EditMarksWithheld)
	}
	if len(snap.Integrity.Unresolved) != 0 || snap.Integrity.Counts.SkipsAdded != 0 {
		t.Errorf("the fold reads %+v with no marks, want nothing", snap.Integrity)
	}
}

// TestEM_AtV4TheMarksAreKeptAndTheFoldReadsNone: the control. In a store
// recorded at scope v4, the default scope of a store with no consent from this
// build, the hook writes the same mark on the execution, but the declaration's
// file_path is withheld (GateDeclaration), so the fold cannot join the mark to
// a write and says nothing. This pins what happens today: a mark is kept and
// nothing reads it. If marks come to be withheld below v5, or the fold reads
// them another way, this test changes with that decision.
func TestEM_AtV4TheMarksAreKeptAndTheFoldReadsNone(t *testing.T) {
	f := newST(t)
	if err := store.WriteRecordScopeMarker(f.st.Root(), store.RecordScopeV4); err != nil {
		t.Fatal(err)
	}
	setSwitch(t, f.st, store.SwitchOn)
	snap, d, x := emRun(t, f)
	if d.FilePath != nil {
		t.Fatalf("premise: a v4 declaration names file_path %q", *d.FilePath)
	}
	if x.EditMarks == nil || x.EditMarks.Added["go.t_skip"] != 1 {
		t.Errorf("the v4 execution holds marks %+v, want go.t_skip added once: marks are written at any scope", x.EditMarks)
	}
	if len(snap.Integrity.Unresolved) != 0 || snap.Integrity.Counts.SkipsAdded != 0 {
		t.Errorf("the fold reads %+v at v4, want nothing: it needs a declaration's file_path", snap.Integrity)
	}
}
