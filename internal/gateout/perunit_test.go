package gateout

import "testing"

// TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit: PerUnit is a set of
// program words kept outside the digested table struct, so nothing in
// TestGO10_TablesPinned would notice a row added without a decision. This
// test makes one: every row of tables() is named here, per-unit or not, and a
// row it does not name fails. A program no row names is not per-unit.
// Break: add a program to PerUnit, or drop go or cargo from it, and a row turns.
func TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit(t *testing.T) {
	want := map[string]bool{
		"go": true, "cargo": true,
		"jest": false, "vitest": false, "pytest": false,
		"make": false, "npm": false, "yarn": false, "pnpm": false, "tox": false, "nox": false,
		"unittest": false, "node": false,
	}
	for _, row := range tables() {
		w, named := want[row.program]
		if !named {
			t.Errorf("row %q is not named here: decide whether it prints one result per package or target", row.program)
			continue
		}
		if got := PerUnit(row.program); got != w {
			t.Errorf("PerUnit(%q) = %v, want %v", row.program, got, w)
		}
	}
	for _, program := range []string{"", "python3", "mvn", "Go"} {
		if PerUnit(program) {
			t.Errorf("PerUnit(%q) = true, want false for a program no row names", program)
		}
	}
}
