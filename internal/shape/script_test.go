package shape

import (
	"slices"
	"testing"
)

// TestIR1e_ScriptWordsNameWhatRunsAndNeverItsData: a script spelled as a path,
// a python file and a shell's file are given, behind timeout and time too; a
// data operand, an inline program, a module, a bare name and a word the shell
// expands are not. Break: give every word of the line.
func TestIR1e_ScriptWordsNameWhatRunsAndNeverItsData(t *testing.T) {
	for _, c := range []struct {
		line string
		want []string
	}{
		{"./scripts/check.sh --strict out.json", []string{"./scripts/check.sh"}},
		{"python3 scripts/check.py", []string{"scripts/check.py"}},
		{"python3 -u scripts/check.py --strict in.json", []string{"scripts/check.py", "in.json"}},
		{"bash scripts/check.sh in.json", []string{"scripts/check.sh"}},
		{"sh -e scripts/check.sh", []string{"scripts/check.sh"}},
		{"timeout 60 ./check.sh", []string{"./check.sh"}},
		{"time python3 check.py", []string{"check.py"}},
		{"bash -c 'exit 1'", nil},
		{"bash", nil},
		{"python3 -c 'raise SystemExit(1)'", nil},
		{"python3 -m pytest tests/a.py", nil},
		{"python3", nil},
		{"grep needle go.mod", nil},
		{"jq . data.json", nil},
		{"checkapi --strict", nil},
		{`python3 "$SCRIPT"`, nil},
		{`bash "$SCRIPT"`, nil},
	} {
		cmds, ok := Commands(c.line)
		if !ok || len(cmds) != 1 {
			t.Fatalf("premise: Commands(%q) = %d commands, %t; want one", c.line, len(cmds), ok)
		}
		if got := ScriptWords(cmds[0]); !slices.Equal(got, c.want) {
			t.Errorf("ScriptWords(%q) = %q, want %q", c.line, got, c.want)
		}
	}
	if got := ScriptWords(Command{}); got != nil {
		t.Errorf("ScriptWords of no words = %q, want none", got)
	}
}
