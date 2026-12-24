package verify

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestFactGate pins when a failed call states the fact of a gate: the call ran
// that gate and nothing beside it, and the gate itself failed.
func TestFactGate(t *testing.T) {
	compiled := func(match string) *spec.Compiled {
		return &spec.Compiled{
			Sources: []spec.Source{{Trust: spec.Trusted}},
			Gates:   []spec.Declared{{ID: "spec:compat", Gate: spec.Gate{ID: "compat", Argv: []string{"python3", "check.py"}, Match: match}}},
			Rules: []spec.DeclaredRule{{ID: "spec:form", Rule: spec.Rule{ID: "form", Kind: string(spec.FactRule), Gate: "compat",
				Clause: "an entry repeats the whole line"}}},
		}
	}
	for _, c := range []struct {
		name, line, match string
		exit              int
		event             steer.Event
		told              bool
	}{
		{"the gate failed", "python3 check.py --all", "prefix", 1, steer.EventPostToolUseFailure, true},
		{"past a change of directory", "cd sub && python3 check.py", "prefix", 1, steer.EventPostToolUseFailure, true},
		{"it passed", "python3 check.py", "prefix", 0, steer.EventPostToolUse, false},
		{"another command", "python3 other.py", "prefix", 1, steer.EventPostToolUseFailure, false},
		{"beside another command", "python3 check.py && make", "prefix", 1, steer.EventPostToolUseFailure, false},
		{"after another command", "make && python3 check.py", "prefix", 1, steer.EventPostToolUseFailure, false},
		{"it never ran", "python3 check.py", "prefix", 127, steer.EventPostToolUseFailure, false},
		{"more words than an exact gate has", "python3 check.py --all", "exact", 1, steer.EventPostToolUseFailure, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := RulesAtCall(compiled(c.match), RuleCall{Seq: 2, ToolName: "Bash", Command: c.line, Exit: &c.exit}, Point{Seq: 2}, string(c.event)).Findings
			if (len(got) == 1) != c.told {
				t.Fatalf("%d findings, want one %t", len(got), c.told)
			}
			if !c.told {
				return
			}
			if err := got[0].Check(); err != nil {
				t.Fatal(err)
			}
			if want := "gate 'compat' failed in this call; spec rule form states 'an entry repeats the whole line'"; got[0].MaxLevel != steer.LevelNudge ||
				!strings.Contains(got[0].Message.Text(), want) {
				t.Errorf("level %d, note %q, want %q", got[0].MaxLevel, got[0].Message.Text(), want)
			}
		})
	}
}
