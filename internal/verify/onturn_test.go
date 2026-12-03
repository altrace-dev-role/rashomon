package verify

import "testing"

// TestT85v_OnTurnReadsTheMarkMarkTurnWrites: OnTurn reads the off-turn mark
// as markTurn writes it from the projects the turn ran in: a gate of the
// turn's project and a gate with no root read true, a gate of another project
// false; a gate no Stop marked, as on a row read back from a record, reads
// true (row T85, rulings 146 and 149). Break: OnTurn returns the mark itself,
// or reads Required.
func TestT85v_OnTurnReadsTheMarkMarkTurnWrites(t *testing.T) {
	gates := []GateState{
		{Gate: "learned:test:go@a", root: "/work/a", Required: true},
		{Gate: "learned:build:make@b", root: "/work/b"},
		{Gate: "learned:lint:ruff", root: ""},
	}
	markTurn(gates, []string{"/work/a"})
	for pos, want := range []bool{true, false, true} {
		if got := gates[pos].OnTurn(); got != want {
			t.Errorf("gate %q (root %q): OnTurn = %v, want %v", gates[pos].Gate, gates[pos].root, got, want)
		}
	}
	var unmarked GateState
	if !unmarked.OnTurn() {
		t.Errorf("a gate no Stop marked: OnTurn = false, want true")
	}
}
