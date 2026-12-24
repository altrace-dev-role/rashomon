package hook

import (
	"maps"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// weakLine is a Bash call's input.
func weakLine(line string) map[string]any { return map[string]any{"command": line} }

// TestWGH1_ABashLineThatWeakensAGateIsMarkedWhateverTheSwitch: the mark reads
// the command line and no file, so config.json's edit_marks does not gate it:
// absent, off or on, the execution the store reads back holds the id once.
func TestWGH1_ABashLineThatWeakensAGateIsMarkedWhateverTheSwitch(t *testing.T) {
	for _, v := range []string{"", "off", "on"} {
		for line, id := range map[string]string{"git push --no-verify": "gate.skip_flag", "make -i test": "gate.hide_flag"} {
			st := mustOpen(t)
			if v != "" {
				setSwitch(t, st, v)
			}
			x := postedEdit(t, st, "PostToolUse", "Bash", weakLine(line))
			if x.EditMarks == nil || !maps.Equal(x.EditMarks.Added, map[string]int{id: 1}) || len(x.EditMarks.Removed) != 0 ||
				x.EditMarks.Basis != "gate_weakened" || x.EditMarks.Version != 1 || x.EditMarksWithheld != nil {
				t.Errorf("switch %q, %q: marks %+v, withheld %v; want %s once on gate_weakened", v, line, x.EditMarks, x.EditMarksWithheld, id)
			}
		}
	}
}

// TestWGH2_NoMarkWhereNoGateWasWeakened: a failed call, a line that only names
// the flag in its message, and a plain gate leave both keys null.
func TestWGH2_NoMarkWhereNoGateWasWeakened(t *testing.T) {
	for _, c := range []struct{ event, line string }{
		{FailureEvent, "git push --no-verify"},
		{"PostToolUse", `git commit -m "avoid --no-verify"`},
		{"PostToolUse", "go test ./..."},
	} {
		x := postedEdit(t, mustOpen(t), c.event, "Bash", weakLine(c.line))
		if x.EditMarks != nil || x.EditMarksWithheld != nil {
			t.Errorf("%s %q: marks %+v, withheld %v; want neither", c.event, c.line, x.EditMarks, x.EditMarksWithheld)
		}
	}
}

// TestWGH3_ARealLineSpeaksInTheFoldAtV4: at the default record scope, which
// withholds the command and every path, the hook's own mark still reaches
// verify's fold as a gate_weakened entry at the call's declaration.
func TestWGH3_ARealLineSpeaksInTheFoldAtV4(t *testing.T) {
	f := newST(t)
	if err := store.WriteRecordScopeMarker(f.st.Root(), store.RecordScopeV4); err != nil {
		t.Fatal(err)
	}
	f.call("toolu_w", "Bash", weakLine("git commit --no-verify -m wip"), 0)
	run, err := f.st.ReadRun(stSession)
	if err != nil {
		t.Fatal(err)
	}
	if len(run.Declarations) != 1 || run.Declarations[0].ToolUseID != "toolu_w" {
		t.Fatalf("the run holds declarations %+v, want the one call", run.Declarations)
	}
	snap := verify.Evaluate(run, nil, nil, verify.Point{Seq: 1 << 40, SessionID: stSession}, f.now)
	want := verify.IntegrityEntry{Check: verify.GateWeakened, Marker: "gate.skip_flag", Seq: run.Declarations[0].Seq}
	if len(snap.Integrity.Unresolved) != 1 || snap.Integrity.Unresolved[0] != want {
		t.Errorf("the fold's entries %+v, want %+v", snap.Integrity.Unresolved, want)
	}
}
