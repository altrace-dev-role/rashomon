package hook

import (
	"github.com/altrace-dev-role/rashomon/internal/editmarks"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// fillEditMarks sets rec's edit marks (W-M3.7; issue 207): for an Edit or a
// MultiEdit that ended ok, the marks editmarks.Of computes from the call's
// tool_input, on the edit_delta basis, where the person has turned them on. A
// failure event lands nothing, so it has none, and nor has a call that moves
// no id, which is most calls.
//
// Marks are scope-independent: they hold ids from a closed table and counts
// and never text of the edit, so no record scope withholds them. The user's
// switch does, and it ships off: config.json's edit_marks, read only for a
// call that has marks to write, so an edit with none pays no read, keeps them
// only when it is exactly "on". Absent, the execution carries none and says
// nothing, so a person who has not asked for them has nothing new kept. A
// non-empty value the person wrote that is not "on" is a switch they set: the
// execution then carries none and edit_marks_withheld says switched_off. A
// config that does not read says nothing either: no switch was read, so
// neither on nor switched off can be told, and the marks stay off (as the
// steer notes do).
//
// A Bash call's marks are gateMarks', written whatever the switch says: they
// come from the command line alone, and no content of a file is read.
func fillEditMarks(rec *store.Execution, st *store.Store, event, tool string, input []byte) {
	if event == FailureEvent || len(input) == 0 {
		return
	}
	if tool == "Bash" {
		rec.EditMarks = gateMarks(tool, input)
		return
	}
	marks := editmarks.Of(tool, input)
	if marks == nil {
		return
	}
	cfg, err := store.ReadConfig(st.Root())
	if err != nil {
		return
	}
	switch {
	case cfg.EditMarksOn():
		rec.EditMarks = marks
	case cfg.EditMarksSwitchedOff():
		reason := store.WithheldSwitchedOff
		rec.EditMarksWithheld = &reason
	}
}

// gateMarks is the mark of a Bash call whose line weakens a gate: the one id
// shape.WeakenedGate names, counted once, on the gate_weakened basis; nil for
// any other line. It holds a constant and never a byte of the line.
func gateMarks(tool string, input []byte) *store.EditMarks {
	id := shape.WeakenedGate(tool, input)
	if id == "" {
		return nil
	}
	return &store.EditMarks{Added: map[string]int{id: 1}, Removed: map[string]int{}, Basis: shape.GateWeakenedBasis, Version: editmarks.Version}
}
