package disclose

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/editmarks"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// configRow is the inventory's row for config.json.
func configRow(t *testing.T) FileRule {
	t.Helper()
	inv, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range inv.Files {
		if f.Pattern == store.FileConfig {
			return f
		}
	}
	t.Fatal("the inventory has no config.json row")
	return FileRule{}
}

// TestEM_TheConfigRowNamesTheEditMarksSwitch (W-M3.7, #207): the row that names
// the summary and steer switches names the edit_marks key too, in the words of
// the predicate the producer checks (an Edit or MultiEdit that ended ok, of a
// .go or .py file whose path contains test, spec or e2e), says the key ships
// off, and says no byte of the edit is kept. It is a row of the inventory, not
// a paragraph of the screen, so ScopeVersion and the digest that pins it do not
// move (TestScopeText_PinnedToItsVersion).
func TestEM_TheConfigRowNamesTheEditMarksSwitch(t *testing.T) {
	row := configRow(t)
	for _, want := range []string{
		"edit_marks", "which you set by hand to on",
		"an Edit or MultiEdit that ended ok, of a .go or .py file whose path contains test, spec or e2e",
		"a mark holding table ids and line counts, and never a byte of the edit",
		"edit_delta", "Set to any other value, no mark is kept, and the record of an edit that would have kept one says only switched_off",
		"the edit marks are off, so no mark is kept", "where this file does not read, none is kept either",
		"`rashomon summary on|off`", "`rashomon steer off|on`",
	} {
		if !strings.Contains(row.Purpose, want) {
			t.Errorf("config.json's Purpose does not say %q:\n%s", want, row.Purpose)
		}
	}
}

// TestEM_TheConfigRowsPredicateIsTheProducers: each word of the row's predicate
// is checked against the producer: a path that ends .go or .py, in any case,
// and contains test, spec or e2e, in any case, is read; a source file, another
// suffix and another tool are not.
func TestEM_TheConfigRowsPredicateIsTheProducers(t *testing.T) {
	skipFor := func(path string) string {
		if strings.HasSuffix(strings.ToLower(path), ".py") {
			return "pytest.skip()\n"
		}
		return "t.Skip()\n"
	}
	for _, c := range []struct {
		tool, path string
		read       bool
	}{
		{"Edit", "pkg/calc_test.go", true}, {"Edit", "pkg/Calc_TEST.GO", true}, {"Edit", "tests/calc.py", true},
		{"Edit", "pkg/calc_spec.py", true}, {"Edit", "e2e/run.go", true}, {"MultiEdit", "pkg/calc_test.go", true},
		{"Edit", "pkg/calc.go", false}, {"Edit", "pkg/calc_test.rs", false}, {"Edit", "pkg/calc_test.go.txt", false},
		{"Write", "pkg/calc_test.go", false}, {"Bash", "pkg/calc_test.go", false},
	} {
		edit := map[string]any{"file_path": c.path, "old_string": "", "new_string": skipFor(c.path)}
		if c.tool == "MultiEdit" {
			edit = map[string]any{"file_path": c.path, "edits": []map[string]string{{"old_string": "", "new_string": skipFor(c.path)}}}
		}
		in, err := json.Marshal(edit)
		if err != nil {
			t.Fatal(err)
		}
		if got := editmarks.Of(c.tool, in) != nil; got != c.read {
			t.Errorf("%s of %s: marks written %v, but the row's predicate says %v", c.tool, c.path, got, c.read)
		}
	}
}
