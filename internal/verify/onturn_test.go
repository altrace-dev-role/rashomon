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
	markTurn(gates, []string{"/work/a"}, false)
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

// TestT89_QuietOffAndMarkTurnReadOneTable pins 9(f) (row T89, ruling 201
// item 4) as a truth table over the three inputs of the predicate: whether
// the row owes nothing, the turn's projects, and whether the turn wrote.
// quietOff (the flag) and markTurn (the line) read one predicate, so each
// row checks both: a row that owes nothing leaves the flag and the line on a
// turn that wrote, even where a call ran in its project; a read-only turn
// keeps it there as before; projects nil leaves none out whatever wrote says
// (fail closed); and a row that owes a run, by a relevant write at its root
// or an unnamed write anywhere, is never left out by wrote. A row in another
// project is off the turn whatever it owes (card F2), and only a row that
// owes nothing leaves the flag (ruling 190 item 4).
// Rows where send-52's form B, ruled out by ruling 202, would answer
// otherwise carry bDiffers and are logged (ruling 202 item 4(c)).
// Break: drop owesNothing from markTurn's new term, drop projects != nil from
// either, or read wrote alone.
func TestT89_QuietOffAndMarkTurnReadOneTable(t *testing.T) {
	const root = "/work/a"
	owes := GateState{Gate: "learned:test:pytest", State: Absent, root: root}
	wrote1 := owes
	wrote1.WritesSinceGreen = 1
	unnamed1 := owes
	unnamed1.UnknownTarget = 1
	noRoot := owes
	noRoot.root = ""
	here, there := []string{root}, []string{"/work/b"}
	for _, c := range []struct {
		name     string
		g        GateState
		projects []string
		wrote    bool
		quiet    bool
		off      bool
		bDiffers string // where send-52's form B would answer otherwise (ruling 202 item 4(c))
	}{
		{"owes nothing, its project, read-only turn", owes, here, false, false, false, ""},
		{"owes nothing, its project, the turn wrote", owes, here, true, true, true, "B keeps the row on where a write of the turn lies at its root, a file no check is owed for (docs, CI, generated)"},
		{"owes nothing, projects unknown, the turn wrote", owes, nil, true, false, false, ""},
		{"owes nothing, projects unknown, read-only turn", owes, nil, false, false, false, ""},
		{"owes nothing, another project, read-only turn", owes, there, false, true, true, ""},
		{"owes nothing, another project, the turn wrote", owes, there, true, true, true, ""},
		{"a relevant write at its root, the turn wrote", wrote1, here, true, false, false, ""},
		{"an unnamed write, the turn wrote", unnamed1, here, true, false, false, ""},
		{"a relevant write at its root, another project", wrote1, there, false, false, true, ""},
		{"owes nothing, no root, the turn wrote", noRoot, here, true, true, true, "B never leaves out a row with no root; owing nothing, its turn wrote only files no check is owed for"},
		{"owes nothing, no root, read-only turn", noRoot, here, false, false, false, ""},
	} {
		if c.bDiffers != "" {
			t.Logf("MEASURE T89t A and B differ on %q: %s", c.name, c.bDiffers)
		}
		g := c.g
		if got := quietOff(&g, c.projects, c.wrote); got != c.quiet {
			t.Errorf("%s: quietOff = %v, want %v", c.name, got, c.quiet)
		}
		gates := []GateState{c.g}
		markTurn(gates, c.projects, c.wrote)
		if got := !gates[0].OnTurn(); got != c.off {
			t.Errorf("%s: off the turn = %v, want %v", c.name, got, c.off)
		}
	}
}
