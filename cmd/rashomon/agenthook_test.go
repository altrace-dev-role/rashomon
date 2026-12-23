package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// asked is what `rashomon hook --agent` prints for one payload, with more on its
// command line after the event. Any exit but 0 fails the test.
func asked(t *testing.T, name, event string, in map[string]any, more ...string) string {
	t.Helper()
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	return askedRaw(t, bytes.NewReader(raw), append([]string{"--agent", name, "--event", event}, more...)...)
}

func askedRaw(t *testing.T, in io.Reader, args ...string) string {
	t.Helper()
	var out, errs bytes.Buffer
	if code := run(append([]string{"hook"}, args...), in, &out, &errs); code != exitOK {
		t.Fatalf("hook %v: exit %d: %s", args, code, errs.String())
	}
	return out.String()
}

// The three agents' payloads for one session in dir.
func codexSays(dir, event string, more map[string]any) map[string]any {
	in := map[string]any{"hook_event_name": event, "session_id": "s1", "cwd": dir}
	for k, v := range more {
		in[k] = v
	}
	return in
}

func codexEdit(dir, path string) map[string]any {
	return codexSays(dir, "PostToolUse", map[string]any{"tool_name": "apply_patch", "tool_use_id": "t",
		"tool_input":    map[string]any{"command": "*** Begin Patch\n*** Update File: " + path + "\n@@\n-a\n+b\n*** End Patch"},
		"tool_response": "Exit code: 0\nOutput:\nSuccess"})
}

// agentLines are the exposure lines of every server run, oldest first.
func agentLines(t *testing.T, home string) (lines []steer.Line) {
	t.Helper()
	st, err := store.OpenExisting(home)
	if err != nil {
		t.Fatal(err)
	}
	runs, err := st.ServerRuns()
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range runs {
		raw, _, err := st.ReadSteer(run)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range raw {
			var l steer.Line
			if err := json.Unmarshal(b, &l); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, l)
		}
	}
	if runs, err := st.Runs(); err != nil || len(runs) > 0 {
		t.Errorf("another agent's session was recorded: %v, %v", runs, err)
	}
	return lines
}

// agentRules is a spec whose one rule, no-graph, protects the project's graph
// folder.
const agentRules = `{"rashomon_spec": 1, "rules": [{"id": "no-graph", "kind": "protect_path", "paths": ["src/graph/*.ts"], "why": "w", "hard_control": "h"}]}`

// agentHome is a store and an indexed project under agentRules, which the person
// trusts. No variable of the machine that runs the test is in it.
func agentHome(t *testing.T) (home, dir string) {
	t.Helper()
	t.Setenv("CI", "")
	t.Setenv("RASHOMON_STEER_ARM", "")
	home, dir = mcpStore(t), resolvedOr(t.TempDir())
	mcpSpec(t, home, dir)
	cfBindSpecText(t, home, dir, agentRules)
	putFiles(t, dir, map[string]string{"package.json": `{"name": "m"}`,
		"src/graph/load.ts": "export function loadIndex(): number { return 1 }\n",
		"src/graph/two.ts":  "import { loadIndex } from './load'\nexport function two(): number { return loadIndex() }\n",
		"src/main.ts":       "import { loadIndex } from './graph/load'\nloadIndex()\n"})
	if err := graphIndex([]string{dir}, io.Discard); err != nil {
		t.Fatal(err)
	}
	return home, dir
}

// Whatever a hook is given, it exits 0 and prints the event's own word for
// nothing: a payload that is not one, an event or an agent it does not know, a
// panic, another install's entry, a store that is not there. It makes no store.
// Break: let a panic out, and Cursor reads exit 2 as a refusal of the act.
func TestHookAgent_SaysNothingAndExitsZeroOnWhatItCannotAnswer(t *testing.T) {
	home, dir := agentHome(t)
	start := map[string]any{"hook_event_name": "sessionStart", "conversation_id": "c", "cwd": dir}
	if out := asked(t, "cursor", "sessionStart", start); !strings.Contains(out, "rashomon brief:") {
		t.Fatalf("the payload every case below breaks is not answered: %q", out)
	}
	cursor := []string{"--agent", "cursor", "--event", "sessionStart"}
	for name, c := range map[string]struct {
		in   io.Reader
		args []string
		want string
	}{
		"a panic":            {panics{}, cursor, "{}"},
		"no JSON":            {strings.NewReader("hello"), cursor, "{}"},
		"nothing":            {strings.NewReader(""), cursor, "{}"},
		"no session":         {strings.NewReader(`{"cwd":"/"}`), cursor, "{}"},
		"an unknown event":   {strings.NewReader("{}"), []string{"--agent", "cursor", "--event", "someday"}, "{}"},
		"an event that asks": {panics{}, []string{"--agent", "cursor", "--event", "preToolUse"}, ""},
		"codex":              {panics{}, []string{"--agent", "codex", "--event", "SessionStart"}, ""},
		"an unknown agent":   {strings.NewReader("{}"), []string{"--agent", "someone", "--event", "stop"}, ""},
		"no event":           {strings.NewReader("{}"), []string{"--agent", "codex"}, ""},
	} {
		if out := askedRaw(t, c.in, c.args...); out != c.want {
			t.Errorf("%s: %q, want %q", name, out, c.want)
		}
	}
	if out := asked(t, "cursor", "sessionStart", start, "--install", strings.Repeat("a", 32)); out != "{}" {
		t.Errorf("another install's entry was answered: %q", out)
	}
	if n := len(agentLines(t, home)); n != 1 {
		t.Errorf("%d lines, want the one answer's", n)
	}
	gone := filepath.Join(t.TempDir(), "purged")
	t.Setenv("RASHOMON_HOME", gone)
	if out := asked(t, "cursor", "sessionStart", start); out != "{}" {
		t.Errorf("with no store: %q", out)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Error("a hook made a store")
	}
}

// An agent that starts with nothing is given the project's brief, once for each
// time it does, and one that resumes still has it. What was given is one line a
// piece in one log of the session's, marked as nobody's request, with no word of
// the answer in it. A subagent shares the session and not its context, so its log
// is its own.
func TestHookAgent_AFreshContextIsGivenTheBrief(t *testing.T) {
	home, dir := agentHome(t)
	fresh := 0
	for _, c := range []struct {
		name, event string
		in          map[string]any
		want        bool
	}{
		{"codex", "SessionStart", codexSays(dir, "SessionStart", map[string]any{"source": "startup"}), true},
		{"codex", "SessionStart", codexSays(dir, "SessionStart", map[string]any{"source": "compact"}), true},
		{"codex", "SessionStart", codexSays(dir, "SessionStart", map[string]any{"source": "clear"}), true},
		{"codex", "SubagentStart", codexSays(dir, "SubagentStart", map[string]any{"agent_id": "a"}), true},
		{"codex", "SessionStart", codexSays(dir, "SessionStart", map[string]any{"source": "resume"}), false},
		{"codex", "PreCompact", codexSays(dir, "PreCompact", nil), false},
		{"codex", "Stop", codexSays(dir, "Stop", nil), false},
		{"cursor", "sessionStart", map[string]any{"conversation_id": "s1", "workspace_roots": []string{dir}, "cursor_version": "2.1"}, true},
		{"gemini", "SessionStart", map[string]any{"conversationId": "s1", "workspacePaths": []string{dir}}, true},
	} {
		out := asked(t, c.name, c.event, c.in)
		if got := strings.Contains(out, "rashomon brief: ") && strings.Contains(out, "build: package.json"); got != c.want || strings.Contains(out, "rashomon report") {
			t.Errorf("%s %s %v: %q", c.name, c.event, c.in["source"], out)
		}
		if c.want {
			fresh++
		}
	}
	lines := agentLines(t, home)
	runs := map[string]int{}
	for _, l := range lines {
		if l.Event != "agent_hook" || l.Channel != "agent_hook" || l.Pattern != steer.ToolBrief || l.Project != dir || string(l.Slots["fresh"]) != "true" {
			t.Errorf("a line reads %+v", l)
		}
		runs[l.HarnessID+" "+l.SessionID]++
		if b, _ := json.Marshal(l); bytes.Contains(b, []byte("instructions")) {
			t.Errorf("a line holds the answer's words: %s", b)
		}
	}
	st, err := store.OpenExisting(home)
	if err != nil {
		t.Fatal(err)
	}
	for who, want := range map[string]int{"codex " + st.AgentRun("codex", "s1"): 3, "codex " + st.AgentRun("codex", "s1/a"): 1,
		"cursor " + st.AgentRun("cursor", "s1"): 1, "gemini " + st.AgentRun("gemini", "s1"): 1} {
		if runs[who] != want {
			t.Errorf("%s has %d lines, want %d", who, runs[who], want)
		}
	}
	if len(lines) != fresh || len(runs) != 4 {
		t.Errorf("%d lines in %d logs, want %d in 4", len(lines), len(runs), fresh)
	}
	if log, _, _ := said(t, "steer", "log", "--all"); strings.Count(log, "  agent_hook  autosteer_brief  level nudge  delivered") != fresh {
		t.Errorf("steer log says\n%s", log)
	}
}

// A prompt is answered with what the index holds for it, where the agent's hook
// can carry an answer, and with nothing when it holds nothing. The prompt is in
// no file, and nothing is written into the project.
func TestHookAgent_APromptIsGivenWhatTheIndexHolds(t *testing.T) {
	home, dir := agentHome(t)
	before, _ := filepath.Glob(filepath.Join(dir, ".rashomon", "*"))
	const prompt = "rename loadIndex in src/graph/load.ts to readIndex please"
	for name, c := range map[string]struct {
		event string
		in    map[string]any
		want  bool
	}{
		"codex":  {"UserPromptSubmit", codexSays(dir, "", map[string]any{"prompt": prompt}), true},
		"gemini": {"PreInvocation", map[string]any{"conversationId": "s1", "cwd": dir, "lastUserInput": prompt, "invocationNum": 0}, true},
		"cursor": {"beforeSubmitPrompt", map[string]any{"conversation_id": "s1", "cwd": dir, "prompt": prompt}, false},
	} {
		delete(c.in, "hook_event_name")
		out := asked(t, name, c.event, c.in)
		if got := strings.Contains(out, "src/graph/load.ts"); got != c.want || !c.want && out != "" {
			t.Errorf("%s: %q", name, out)
		}
	}
	if out := asked(t, "codex", "UserPromptSubmit", codexSays(dir, "UserPromptSubmit", map[string]any{"prompt": "thank you very much, that is all for today"})); out != "" {
		t.Errorf("a prompt about nothing here: %q", out)
	}
	if n := len(agentLines(t, home)); n != 2 {
		t.Errorf("%d lines, want one for each answer that went out", n)
	}
	if after, _ := filepath.Glob(filepath.Join(dir, ".rashomon", "*")); len(after) != len(before) {
		t.Errorf("a hook wrote into the project: %v", after)
	}
	_ = filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if b, err := os.ReadFile(p); err == nil && bytes.Contains(b, []byte("readIndex")) {
			t.Errorf("%s holds the prompt", p)
		}
		return nil
	})
}

// An edit that meets a rule is answered with the rule, once: the agent still has
// what it was told, until its context starts over. One that meets none, or whose
// rules the person has not trusted, is answered with nothing.
func TestHookAgent_AnEditIsGivenTheRuleItMetOnce(t *testing.T) {
	home, dir := agentHome(t)
	rule := func(what, out string, want bool) {
		t.Helper()
		if got := strings.Contains(out, "no-graph"); got != want {
			t.Errorf("%s: %q", what, out)
		}
	}
	edit := func(path string) string { return asked(t, "codex", "PostToolUse", codexEdit(dir, path)) }
	rule("an edit of another file", edit("src/main.ts"), false)
	rule("the first edit", edit("src/graph/load.ts"), true)
	rule("the second", edit("src/graph/load.ts"), false)
	rule("another file under the rule", edit("src/graph/two.ts"), false)
	helper := codexEdit(dir, "src/graph/load.ts")
	helper["agent_id"] = "a"
	rule("a subagent's edit", asked(t, "codex", "PostToolUse", helper), true)
	asked(t, "codex", "SubagentStart", codexSays(dir, "SubagentStart", map[string]any{"agent_id": "b"}))
	rule("after another subagent began", edit("src/graph/load.ts"), false)
	asked(t, "codex", "UserPromptSubmit", codexSays(dir, "", map[string]any{"prompt": "rename loadIndex in src/graph/load.ts to readIndex please"}))
	rule("after a prompt", edit("src/graph/load.ts"), false)
	asked(t, "codex", "SessionStart", codexSays(dir, "SessionStart", map[string]any{"source": "compact"}))
	rule("after a compaction", edit("src/graph/load.ts"), true)
	write := map[string]any{"conversation_id": "s1", "cwd": dir, "tool_name": "Write", "tool_use_id": "t",
		"tool_input": map[string]any{"file_path": filepath.Join(dir, "src/graph/load.ts"), "content": "x"}, "tool_output": "{}"}
	rule("another agent's edit", asked(t, "cursor", "postToolUse", write), true)
	failed := codexEdit(dir, "src/graph/load.ts")
	failed["session_id"], failed["tool_response"] = "s2", "Exit code: 1\nOutput:\npatch rejected"
	rule("an edit that did not land", asked(t, "codex", "PostToolUse", failed), false)
	told := 0
	for _, l := range agentLines(t, home) {
		if l.Pattern == steer.ToolConflicts {
			told++
			if string(l.Slots["rule_ids"]) != `["no-graph"]` {
				t.Errorf("a line names %s", l.Slots["rule_ids"])
			}
		}
	}
	if told != 4 {
		t.Errorf("%d lines about a rule, want 4", told)
	}
	writeRepoSpec(t, dir, strings.ReplaceAll(agentRules, "no-graph", "no-graph-2"))
	other := codexEdit(dir, "src/graph/load.ts")
	other["session_id"] = "s3"
	rule("a rule nobody trusts", asked(t, "codex", "PostToolUse", other), false)
}

// What the person turned off is off for every agent: the notes, for all projects
// or one; the recording; and a run nobody watches, until they opt in to it. The
// lab's off arm says nothing and keeps the line that says so.
func TestHookAgent_ThePersonsSwitchesHold(t *testing.T) {
	speaks := func(t *testing.T, dir string) bool {
		t.Helper()
		return asked(t, "codex", "SessionStart", codexSays(dir, "SessionStart", nil)) != ""
	}
	key := func(dir string) string { return strconv.Quote(dir) }
	for name, c := range map[string]struct {
		config, ci string
		speaks     bool
	}{
		"nothing set":             {"", "", true},
		"off for every project":   {`{"steer_user":"off"}`, "", false},
		"off here":                {`{"steer_projects":{HERE:"off"}}`, "", false},
		"off elsewhere":           {`{"steer_projects":{"/elsewhere":"off"}}`, "", true},
		"a config that is broken": {`{`, "", false},
		"nobody watches":          {"", "true", false},
		"and that is asked for":   {`{"steer_headless":true}`, "true", true},
	} {
		t.Run(name, func(t *testing.T) {
			home, dir := agentHome(t)
			t.Setenv("CI", c.ci)
			if c.config != "" {
				if err := os.WriteFile(filepath.Join(home, store.FileConfig), []byte(strings.ReplaceAll(c.config, "HERE", key(dir))), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if got := speaks(t, dir); got != c.speaks {
				t.Errorf("speaks %v, want %v", got, c.speaks)
			}
		})
	}
	t.Run("paused", func(t *testing.T) {
		_, dir := agentHome(t)
		t.Setenv("CLAUDECODE", "")
		if _, errs, code := said(t, "pause"); code != exitOK {
			t.Fatal(errs)
		}
		if speaks(t, dir) {
			t.Error("a paused install answered")
		}
	})
	t.Run("the off arm", func(t *testing.T) {
		home, dir := agentHome(t)
		if err := store.WriteLab(home); err != nil {
			t.Fatal(err)
		}
		t.Setenv("RASHOMON_STEER_ARM", "off")
		if speaks(t, dir) {
			t.Error("the off arm answered")
		}
		lines := agentLines(t, home)
		if len(lines) != 1 || lines[0].State != steer.LineStateSuppressed || lines[0].Arm != steer.ArmOff {
			t.Errorf("the lines are %+v, want one withheld", lines)
		}
	})
}
