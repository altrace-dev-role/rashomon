package disclose

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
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
// the predicate the producer checks (an Edit, MultiEdit or Write that ended ok,
// of a source file in one of eight languages; suppressions in every such file,
// the rest where the path contains test, spec or e2e), names the two reads of a
// file, before a Write and of its head after, says the key ships off, and says no byte of the edit is kept. It is a row of the inventory, not
// a paragraph of the screen, so ScopeVersion and the digest that pins it do not
// move (TestScopeText_PinnedToItsVersion).
func TestEM_TheConfigRowNamesTheEditMarksSwitch(t *testing.T) {
	row := configRow(t)
	for _, want := range []string{
		"`rashomon edit-marks on|off`, the key edit_marks, for you in every project",
		"an Edit, MultiEdit or Write that ended ok, of a Go, Python, JavaScript or TypeScript, Rust, JVM (Java, Kotlin, Scala, Groovy), Ruby, PHP or .NET (C#, F#) source file",
		"a mark holding table ids and line counts, and never a byte of the edit",
		"suppressions", "counted in source files and test files alike", "counted only where the path contains test, spec or e2e",
		"the file it replaces is read before the call, up to 1 MiB, and only its counts per id are kept",
		"its first 1 KiB is read for a generator's header", editmarks.GeneratedHeader,
		editmarks.Basis, editmarks.BasisWrite, editmarks.BasisWriteUnread,
		"Set to any other quoted word, no mark is kept and no file is read for one, and the record of a call that would have kept one says only switched_off; set to an empty one, it reads as absent",
		"the edit marks are off, so no mark is kept", "where this file does not read, none is kept either",
		"`rashomon summary on|off`", "`rashomon steer off|on`",
	} {
		if !strings.Contains(row.Purpose, want) {
			t.Errorf("config.json's Purpose does not say %q:\n%s", want, row.Purpose)
		}
	}
}

// TestEM_TheConfigRowsPredicateIsTheProducers: each word of the row's predicate
// is checked against the producer: a skip is read at a path that is in a
// language of the table and contains test, spec or e2e, each in any case, and
// not in a source file, another suffix or another tool's call; a suppression is
// read in a source file of each language the row names; and a Write is read by
// its own entry.
func TestEM_TheConfigRowsPredicateIsTheProducers(t *testing.T) {
	for _, ext := range []string{"go", "py", "js", "ts", "rs", "java", "kt", "scala", "groovy", "rb", "php", "cs", "fs"} {
		in, err := json.Marshal(map[string]string{"file_path": "src/a." + ext, "content": "x() // nosemgrep\n"})
		if err != nil {
			t.Fatal(err)
		}
		if editmarks.OfWrite(in, nil) == nil {
			t.Errorf("a suppression written to a .%s source file has no mark, but the row says it has", ext)
		}
	}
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

// TestEM_TheConfigRowsSwitchWordsAreTheReaders: each word the row uses for the
// key's value is checked against the readers of config.json. Exactly on keeps
// the marks; any other quoted word is a switch the person set; an empty one
// and an absent key are the default and say nothing; and a value that is not
// a quoted word (true, a number) makes the file not read, where none is kept
// either.
func TestEM_TheConfigRowsSwitchWordsAreTheReaders(t *testing.T) {
	for _, c := range []struct {
		file                        string
		on, switchedOff, unreadable bool
	}{
		{`{"edit_marks":"on"}`, true, false, false},
		{`{"edit_marks":"off"}`, false, true, false},
		{`{"edit_marks":"On"}`, false, true, false},
		{`{"edit_marks":"true"}`, false, true, false},
		{`{"edit_marks":""}`, false, false, false},
		{`{}`, false, false, false},
		{`{"edit_marks":true}`, false, false, true},
		{`{"edit_marks":1}`, false, false, true},
	} {
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, store.FileConfig), []byte(c.file), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := store.ReadConfig(root)
		if got := errors.Is(err, store.ErrConfigUnreadable); got != c.unreadable {
			t.Errorf("%s: does not read %v (%v), but the row's words say %v", c.file, got, err, c.unreadable)
		}
		if cfg.EditMarksOn() != c.on || cfg.EditMarksSwitchedOff() != c.switchedOff {
			t.Errorf("%s: on %v and switched off %v, but the row's words say %v and %v",
				c.file, cfg.EditMarksOn(), cfg.EditMarksSwitchedOff(), c.on, c.switchedOff)
		}
	}
}
