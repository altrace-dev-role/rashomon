package acceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The hook files `watch --agent all` writes hold commands that a shell runs: each
// answers its agent's session start with the project's brief, in the form that
// agent reads, and exits 0 on a payload it cannot read. detach gives back the
// files there were.
func TestAgentHooks_WhatWatchInstallsAnswers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the installed line is run by sh here")
	}
	// A runner sets CI, and under CI an agent's hook says nothing without
	// the opt-in to a session nobody watches (notesOff): the brief this test
	// reads would be withheld. The commands below run with this process's
	// environment, so CI is cleared here, as the other tests of a note pass
	// "CI=" to theirs.
	t.Setenv("CI", "")
	e := newEnv(t)
	e.cwd = t.TempDir()
	if err := os.WriteFile(filepath.Join(e.cwd, "go.mod"), []byte("module here\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	file := func(parts ...string) string { return filepath.Join(append([]string{e.fakeHome}, parts...)...) }
	const theirs = "{\n  \"hooks\": {\n    \"Stop\": [\n      {\"hooks\": [{\"type\": \"command\", \"command\": \"say done\"}]}\n    ]\n  }\n}\n"
	for _, d := range []string{file(".codex"), file(".cursor"), file(".gemini", "antigravity")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file(".codex", "hooks.json"), []byte(theirs), 0o600); err != nil {
		t.Fatal(err)
	}
	if res := e.run("", nil, "watch", "--agent", "all", "--yes"); res.exitCode != 0 || !strings.Contains(res.stdout, "type /hooks") {
		t.Fatalf("watch --agent all: exit %d\n%s%s", res.exitCode, res.stdout, res.stderr)
	}
	for path, c := range map[string]struct{ event, payload, opens string }{
		file(".codex", "hooks.json"):            {"SessionStart", `{"hook_event_name":"SessionStart","source":"startup","session_id":"s","cwd":CWD}`, `{"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"rashomon brief: `},
		file(".cursor", "hooks.json"):           {"sessionStart", `{"hook_event_name":"sessionStart","conversation_id":"s","cwd":CWD}`, `{"additional_context":"rashomon brief: `},
		file(".gemini", "config", "hooks.json"): {"SessionStart", `{"conversationId":"s","workspacePaths":[CWD]}`, `{"injectSteps":[{"systemMessage":{"systemMessage":"rashomon brief: `},
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		line := commandFor(t, raw, "--event "+c.event+" ")
		cwd, _ := json.Marshal(e.cwd)
		if res := e.sh(line, strings.ReplaceAll(c.payload, "CWD", string(cwd))); res.exitCode != 0 || !strings.HasPrefix(res.stdout, c.opens) || !strings.Contains(res.stdout, "module here") {
			t.Errorf("%s: exit %d, %q\n%s", path, res.exitCode, res.stdout, res.stderr)
		}
		if res := e.sh(line, "\x00 not JSON"); res.exitCode != 0 || strings.Contains(res.stdout, "rashomon") {
			t.Errorf("%s, no payload: exit %d, %q", path, res.exitCode, res.stdout)
		}
	}
	if res := e.run("", nil, "steer", "log", "--all"); strings.Count(res.stdout, "agent_hook  autosteer_brief") != 3 {
		t.Errorf("steer log says\n%s%s", res.stdout, res.stderr)
	}
	if res := e.run("", nil, "detach"); res.exitCode != 0 {
		t.Fatalf("detach: %s", res.stderr)
	}
	if b, err := os.ReadFile(file(".codex", "hooks.json")); err != nil || string(b) != theirs {
		t.Errorf("detach left %s (%v)", b, err)
	}
	for _, p := range []string{file(".cursor", "hooks.json"), file(".gemini", "config", "hooks.json")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("detach left %s, which nobody but watch made", p)
		}
	}
}

// commandFor is the one command line in a hook file that holds part.
func commandFor(t *testing.T, raw []byte, part string) string {
	t.Helper()
	var found []string
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			if c, ok := v["command"].(string); ok && strings.Contains(c, part) {
				found = append(found, c)
			}
			for _, in := range v {
				walk(in)
			}
		case []any:
			for _, in := range v {
				walk(in)
			}
		}
	}
	var doc any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if walk(doc); len(found) != 1 {
		t.Fatalf("%d commands with %q in\n%s", len(found), part, raw)
	}
	return found[0]
}
