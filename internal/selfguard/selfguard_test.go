package selfguard

import (
	"strings"
	"testing"
)

// TestCRIT62_EveryAgentsVariableIsASignal: each variable an agent sets in the
// processes it starts is a signal by itself, an empty one is none, and the
// refusal names that agent as the one to leave. Claude Code's wins where an
// agent runs in another's terminal.
func TestCRIT62_EveryAgentsVariableIsASignal(t *testing.T) {
	env := func(set map[string]string) func(string) string {
		return func(name string) string { return set[name] }
	}
	want := map[string]string{
		"CLAUDECODE":        "Claude Code",
		"CODEX_SANDBOX":     "Codex",
		"CODEX_CI":          "Codex",
		"CURSOR_AGENT":      "Cursor",
		"CURSOR_TRACE_ID":   "Cursor",
		"ANTIGRAVITY_AGENT": "Antigravity",
		"GEMINI_CLI":        "Gemini CLI",
	}
	for name, agent := range want {
		if got := AgentSignal(env(map[string]string{name: "1"})); got != name {
			t.Errorf("%s=1: signal %q", name, got)
		}
		if got := AgentSignal(env(map[string]string{name: ""})); got != "" {
			t.Errorf("%s set empty: signal %q, want none", name, got)
		}
		text := Refusal(name, "purge deletes your record", "purge", "removed").Error()
		if !strings.Contains(text, "in a terminal outside "+agent+": `rashomon purge`. Nothing was removed. ("+name+" is set here: "+agent+" sets it") {
			t.Errorf("%s: the refusal is %q", name, text)
		}
		if bang := strings.Contains(text, "`!`"); bang != (name == EnvClaudeCode) {
			t.Errorf("%s: the refusal speaks of a ! line: %t", name, bang)
		}
	}
	if got := len(Signals()); got != len(want) {
		t.Errorf("%d signals, want the %d named here", got, len(want))
	}
	if got := AgentSignal(env(map[string]string{"CURSOR_TRACE_ID": "x", "CLAUDECODE": "1"})); got != EnvClaudeCode {
		t.Errorf("Claude Code in Cursor's terminal: signal %q", got)
	}
}
