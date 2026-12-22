package acceptance

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// claudeCodeToolEvent is a hook payload as Claude Code 2.1.345 and later sends
// it on a tool event: the fields the event always had, the transcript where the
// caller says it is, and the model, context_window and effort fields that
// release added to the common input (code.claude.com/docs/en/hooks, "common
// input fields"). The page lists the events that carry them as "events such
// as", so nothing here depends on which events do.
func claudeCodeToolEvent(t *testing.T, payload, transcript string) string {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(payload), &body); err != nil {
		t.Fatalf("payload is not JSON: %v", err)
	}
	body["transcript_path"] = transcript
	body["model"] = "claude-sonnet-5"
	body["context_window"] = map[string]any{"context_window_size": 200000}
	body["effort"] = map[string]any{"level": "high"}
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("building payload: %v", err)
	}
	return string(b)
}

// harnessStandDowns is every stand-down harness_counts.json holds, across every
// harness and every day; a file nothing wrote reads as none.
func harnessStandDowns(t *testing.T, e *env) int {
	t.Helper()
	if _, err := os.Stat(harnessCountsPath(e)); errors.Is(err, fs.ErrNotExist) {
		return 0
	}
	n := 0
	for _, entry := range readHarnessCountsFile(t, e).Counts {
		for _, d := range entry.Days {
			n += d.StoodDown
		}
	}
	return n
}

// TestAClaudeCodeSessionThatSendsModelOnItsToolEventsIsStillRecorded: before
// Claude Code 2.1.345, model off SessionStart meant Codex, so a session whose
// tool events carry it was stood down at its first call and recorded nothing,
// and only rashomon status said so. The first three rows are that session in the
// three ways the environment's own shield does not cover: the entry point is
// not on the allowlist, the transcript is not under this config directory, or
// neither names Claude Code and only the transcript's layout does. Each leaves
// a declaration, an execution and the end line. The last row sends the same
// fields with no Claude Code signal at all and must still stand down, so the
// rows above cannot pass by model never counting.
func TestAClaudeCodeSessionThatSendsModelOnItsToolEventsIsStillRecorded(t *testing.T) {
	const layoutSession = "6f1c9a2e-3b4d-4e5f-8a7b-9c0d1e2f3a4b"
	for _, tc := range []struct {
		name       string
		extraEnv   []string
		transcript func(e *env) string
		recorded   bool
	}{
		{
			name:       "an entry point the allowlist does not name, transcript under the config directory",
			extraEnv:   []string{"CLAUDE_CODE_ENTRYPOINT=claude-desktop-3p"},
			transcript: func(e *env) string { return filepath.Join(e.configDir, "projects", "p1", testSession+".jsonl") },
			recorded:   true,
		},
		{
			name:       "an allowlisted entry point, transcript under another config directory",
			transcript: func(*env) string { return "/other/state/projects/p1/" + testSession + ".jsonl" },
			recorded:   true,
		},
		{
			name:       "no entry point, the projects/<dir>/<uuid>.jsonl layout under another config directory",
			extraEnv:   []string{"CLAUDE_CODE_ENTRYPOINT="},
			transcript: func(*env) string { return "/ci/state/projects/-work-p/" + layoutSession + ".jsonl" },
			recorded:   true,
		},
		{
			name:       "no entry point and a Codex rollout transcript stays stood down",
			extraEnv:   []string{"CLAUDE_CODE_ENTRYPOINT="},
			transcript: func(*env) string { return "/tmp/codex/rollout.jsonl" },
			recorded:   false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.watched(testSession)
			transcript := tc.transcript(e)

			hook := e.hook(claudeCodeToolEvent(t, defaultPayload().build(t), transcript), tc.extraEnv...)
			post := e.post(claudeCodeToolEvent(t, failurePayload(t, testToolUseID, "Exit code 1", false, 30), transcript), tc.extraEnv...)
			line, spoke := e.recapLine(claudeCodeToolEvent(t, stopPayload(testSession, "Ran the command as requested.", false), transcript), tc.extraEnv...)
			if hook.exitCode != 0 || post.exitCode != 0 {
				t.Fatalf("hook exit %d, post exit %d, want 0 from both: a recorder never blocks the agent", hook.exitCode, post.exitCode)
			}

			decls, execs := len(e.declarations(testSession)), len(e.executions(testSession))
			if !tc.recorded {
				if decls != 0 || execs != 0 || spoke {
					t.Errorf("declarations = %d, executions = %d, recap spoke = %v (%q), want none: model with no "+
						"Claude Code signal is still Codex's", decls, execs, spoke, line)
				}
				if harnessStandDowns(t, e) == 0 {
					t.Error("harness_counts.json counted no stand-down for a payload that stood down")
				}
				return
			}
			if decls != 1 {
				t.Errorf("declarations = %d, want 1: the PreToolUse that carried model was not recorded", decls)
			}
			if execs != 1 {
				t.Errorf("executions = %d, want 1: the failure event that carried model was not recorded", execs)
			}
			if !spoke || !strings.Contains(line, "1 recorded failure") {
				t.Errorf("the Stop that carried model printed %q (spoke: %v), want its own recorded failure", line, spoke)
			}
			if n := harnessStandDowns(t, e); n != 0 {
				t.Errorf("harness_counts.json counted %d stand-down(s) for a Claude Code session", n)
			}
		})
	}
}
