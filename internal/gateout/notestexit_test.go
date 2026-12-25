package gateout

import "testing"

// TestMO1_NoTestExitNamesTheRowsThatExitOnTheirOwn: NoTestExit reads the
// noTestExit mark of a row, and a row added with no mark has none, so a new
// row would take that reading with no one deciding it. This test makes the
// decision: every row of tables() is named here with the exit its runner gives
// on its own for a run that ran no test, 0 for none, and a row it does not name
// fails. A program no row names has none. The mark is in the table's digest, so
// moving one with no new RulesVersion fails TestGO10_TablesPinned as well.
// Break: drop the mark from pytest or unittest, mark another row, or read a
// program no row names.
func TestMO1_NoTestExitNamesTheRowsThatExitOnTheirOwn(t *testing.T) {
	want := map[string]int{
		"pytest": 5, "unittest": 5, "pest": 1,
		"go": 0, "cargo": 0, "jest": 0, "vitest": 0, "node": 0, "mvn": 0, "gradle": 0, "ctest": 0, "swift": 0, "dotnet": 0, "mix": 0,
		"make": 0, "npm": 0, "yarn": 0, "pnpm": 0, "tox": 0, "nox": 0, "bun": 0, "bun run": 0,
		"ruff": 0, "golangci-lint": 0, "eslint": 0, "cargo clippy": 0, "mypy": 0, "tsc": 0, "govulncheck": 0,
	}
	for _, row := range tables() {
		w, named := want[row.program]
		if !named {
			t.Errorf("row %q is not named here: decide whether its runner exits on its own for a run that ran no test", row.program)
			continue
		}
		if got := NoTestExit(row.program); got != w {
			t.Errorf("NoTestExit(%q) = %d, want %d", row.program, got, w)
		}
	}
	for _, program := range []string{"", "python3", "bazel", "Pytest"} {
		if got := NoTestExit(program); got != 0 {
			t.Errorf("NoTestExit(%q) = %d, want 0 for a program no row names", program, got)
		}
	}
}
