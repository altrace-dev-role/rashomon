package acceptance

// WR2 (issue 383, ask 4): a turn whose tests may have run in a script no
// list reads ends with the way to make that script count. The Stop's line
// names the call, the file a gate is declared in and the verb that trusts
// it, and following those words makes the same call's run read verified.

import (
	"strings"
	"testing"
)

// wr2Hint is the two lines, for the call the hint names.
func wr2Hint(call string) string {
	return "            If call " + call + " runs your tests, declare it as a gate in\n" +
		"            .claude/rashomon/spec.json, then run rashomon spec trust.\n"
}

const wr2Lead = "declare it as a gate"

// TestWR2_AnUnreadScriptNamesHowToDeclareIt: with a gate the script did not
// name (go.mod) and with none, the line says how. Controls, where no call is
// the tests' or the line has a better step: an edit alone, a run a gate
// read, directly or in the script, a log read with cat, and a spec that is
// there and not trusted, whose own line says so. Break: print the lines on every no-gate turn, or on none.
func TestWR2_AnUnreadScriptNamesHowToDeclareIt(t *testing.T) {
	goMod := map[string]string{"go.mod": "module m\n"}
	bare := map[string]string{"main.txt": "x\n"}
	script := wr1Call{command: "bash scripts/test.sh", stdout: "done\n"}
	for _, c := range []struct {
		name  string
		files map[string]string
		calls []wr1Call
		want  string
	}{
		{"an inferred gate, the script unread", goMod, []wr1Call{script}, wr2Hint("4")},
		{"no gate, the script unread", bare, []wr1Call{script}, wr2Hint("4")},
		{"no gate, the last of two scripts", bare, []wr1Call{script, {command: "./scripts/check.sh", stdout: "fine\n"}}, wr2Hint("7")},
		{"no gate, a script whose run was read and counts for none", bare, []wr1Call{{command: "bash scripts/test.sh", stdout: wr1GoPass}}, wr2Hint("4")},
		{"control: no gate, an edit alone", bare, nil, ""},
		{"control: no gate, a log read with cat", bare, []wr1Call{{command: "cat test.log", stdout: wr1GoPass}}, ""},
		{"control: a direct run", goMod, []wr1Call{{command: "go test ./...", stdout: wr1GoPass}}, ""},
		{"control: a script, then a direct run", goMod, []wr1Call{script, {command: "go test ./...", stdout: wr1GoPass}}, ""},
		{"control: a script whose output was read", goMod, []wr1Call{{command: "bash scripts/test.sh", stdout: wr1GoPass}}, ""},
		{"control: a spec not trusted", map[string]string{".claude/rashomon/spec.json": dghSpec}, []wr1Call{script}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSteerEnv(t)
			line, _ := e.wr1Session(gi1Project(t, c.files), "sess-wr2", c.calls...)
			gb1Columns(t, line)
			if c.want == "" && strings.Contains(line, wr2Lead) || !strings.Contains(line, c.want) {
				t.Errorf("Stop line:\n%s\nwant the hint %q", line, c.want)
			}
		})
	}
}

// TestWR2_DeclaringTheScriptMakesItsRunCount: the hint's own words, followed:
// the script declared as a gate and the spec trusted, the same call, whose
// output still names no runner, reads verified, and the hint is gone; a
// script no gate declares says nothing of declaring where a spec already
// does. Break: name a step that does not make the run count, or keep the
// hint under a trusted spec.
func TestWR2_DeclaringTheScriptMakesItsRunCount(t *testing.T) {
	const doc = `{"rashomon_spec": 1, "gates": [{"id": "suite", "kind": "test", "argv": ["bash", "scripts/test.sh"]}]}`
	for _, c := range []struct{ name, command, want string }{
		{"the declared script", "bash scripts/test.sh", "verified - "},
		{"another script", "bash scripts/other.sh", "suite"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newSteerEnv(t)
			dir, path := dghProject(t, doc)
			e.trust(path)
			line, _ := e.wr1Session(dir, "sess-wr2b", wr1Call{command: c.command, stdout: "done\n"})
			if !strings.Contains(line, c.want) || strings.Contains(line, wr2Lead) {
				t.Errorf("Stop line:\n%s\nwant %q and no hint", line, c.want)
			}
		})
	}
}
