package gateout

import "testing"

// TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit: PerUnit reads the
// perUnit mark of a row, and a row added with no mark is not per-unit, so a new
// row would take that reading with no one deciding it. This test makes the
// decision: every row of tables() is named here, per-unit or not, and a row it
// does not name fails. A program no row names is not per-unit. The mark is in
// the table's digest, so moving one with no new RulesVersion fails
// TestGO10_TablesPinned as well.
// Break: mark a row that prints one result for the run, or drop the mark from
// go or cargo, and a row turns.
func TestMO1_PerUnitNamesTheRowsThatPrintOneResultPerUnit(t *testing.T) {
	want := map[string]bool{
		"go": true, "cargo": true, "mvn": true, "gradle": true, "swift": true, "dotnet": true, "mix": true,
		"jest": false, "vitest": false, "pytest": false, "ctest": false, "pest": false,
		"make": false, "npm": false, "yarn": false, "pnpm": false, "tox": false, "nox": false,
		"unittest": false, "node": false, "bun": false, "bun run": false,
		"ruff": false, "golangci-lint": false, "eslint": false, "cargo clippy": false,
		"mypy": false, "tsc": false, "govulncheck": false,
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
	for _, program := range []string{"", "python3", "bazel", "Go"} {
		if PerUnit(program) {
			t.Errorf("PerUnit(%q) = true, want false for a program no row names", program)
		}
	}
}
