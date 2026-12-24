package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// replayTranscript is a session in which one command failed and was run
// again, on the given day.
func replayTranscript(session string, at time.Time) string {
	rec := func(typ string, off int, body string) string {
		return fmt.Sprintf(`{"type":%q,"sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":%s}}`+"\n",
			typ, session, at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), body)
	}
	call := func(id string) string {
		return `[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"tool run widgets"}}]`
	}
	res := func(id, out string, bad bool) string {
		return fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":%q}]`, id, bad, out)
	}
	return rec("assistant", 1, call("c1")) + rec("user", 2, res("c1", "Error: no such widget in the registry", true)) +
		rec("assistant", 3, call("c2")) + rec("user", 4, res("c2", "all widgets ran", false))
}

// replayHome makes a config directory holding three sessions on two days.
func replayHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(selfguard.EnvClaudeCode, "")
	proj := filepath.Join(dir, "projects", "-w")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i, h := range []int{1, 2, 30} {
		name := fmt.Sprintf("s%d", i)
		if err := os.WriteFile(filepath.Join(proj, name+".jsonl"), []byte(replayTranscript(name, now.Add(-time.Duration(h)*time.Hour))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(proj, "broken.jsonl"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLearnReplay_ReportsFromSyntheticTranscripts(t *testing.T) {
	replayHome(t)
	var out bytes.Buffer
	if err := cmdLearnReplay(nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"act_failure", "1 candidates pass the gate", "<*> run <*> in the whole repository failed with", "base rate:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	// The command's own words that no list knows are masked: the report
	// prints no word the person typed but the runner's.
	if strings.Contains(out.String(), "widgets") {
		t.Errorf("the report prints a typed word:\n%s", out.String())
	}
}

func TestLearnReplay_LabelThenScore(t *testing.T) {
	replayHome(t)
	file := filepath.Join(t.TempDir(), "labels.ndjson")
	var out bytes.Buffer
	if err := cmdLearnReplay([]string{"--label", file}, &out); err != nil {
		t.Fatal(err)
	}
	if err := cmdLearnReplay([]string{"--label", file}, &out); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Errorf("a second --label over the file: %v", err)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	marked := strings.ReplaceAll(string(data), `"mark":""`, `"mark":"yes"`)
	if marked == string(data) {
		t.Fatalf("no rows in\n%s", data)
	}
	if err := os.WriteFile(file, []byte(marked), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := cmdLearnReplay([]string{"--score", file}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "precision 1.000") {
		t.Errorf("score:\n%s", out.String())
	}
}

func TestLearnReplay_LabelRefusedInAnAgentSession(t *testing.T) {
	replayHome(t)
	t.Setenv(selfguard.EnvClaudeCode, "1")
	file := filepath.Join(t.TempDir(), "labels.ndjson")
	if err := cmdLearnReplay([]string{"--label", file}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "only you can run it") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("a file was written")
	}
	if err := cmdLearnReplay(nil, &bytes.Buffer{}); err != nil {
		t.Errorf("the plain report is refused: %v", err)
	}
}

// TestLR1a_TheScoreCommandIsPasteableForAnyLabelFileName holds the one line a
// person copies out of a --label run: it must name the file as a shell reads
// it, so a name with a space or an apostrophe is quoted, and a plain name is
// left bare. The line above it only reports what was written, so it names the
// file as given. Each expectation is built by hand, not by the quoting
// function the command calls.
func TestLR1a_TheScoreCommandIsPasteableForAnyLabelFileName(t *testing.T) {
	for _, tc := range []struct {
		name string
		dir  string // joined under a fresh temp dir; empty means the working directory
		file string
		want func(path string) string // the name as the pasted line must hold it
	}{
		{"a space in the directory", "my labels", "labels.ndjson", func(p string) string { return "'" + p + "'" }},
		{"an apostrophe in the directory", "it's", "labels.ndjson", func(p string) string { return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'" }},
		{"a plain name in the working directory", "", "labels.ndjson", func(p string) string { return p }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			replayHome(t)
			base := t.TempDir()
			file := tc.file
			if tc.dir != "" {
				file = filepath.Join(base, tc.dir, tc.file)
				if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				t.Chdir(base)
			}
			var out bytes.Buffer
			if err := cmdLearnReplay([]string{"--label", file}, &out); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(file); err != nil {
				t.Fatalf("the label file was not written: %v", err)
			}
			lines := strings.Split(out.String(), "\n")
			wantScore := "  rashomon learn replay --score " + tc.want(file)
			var gotScore, gotWrote string
			for _, l := range lines {
				switch {
				case strings.HasPrefix(l, "  rashomon learn replay --score "):
					gotScore = l
				case strings.HasPrefix(l, "wrote "):
					gotWrote = l
				}
			}
			if gotScore != wantScore {
				t.Errorf("score line = %q, want %q", gotScore, wantScore)
			}
			if !strings.HasSuffix(gotWrote, " rows to "+file) {
				t.Errorf("wrote line = %q, want it to end with the name as given, %q", gotWrote, " rows to "+file)
			}
		})
	}
}

func TestLearnReplay_Arguments(t *testing.T) {
	for _, args := range [][]string{{"--days"}, {"--days", "0"}, {"--days", "x"}, {"--bogus", "1"}, {"--score", "f", "--days", "3"}, {"--score", "f", "--label", "g"}} {
		if _, err := replayArgs(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if o, err := replayArgs([]string{"--days", "3", "--label", "f"}); err != nil || o.days != 3 || o.label != "f" {
		t.Errorf("%+v %v", o, err)
	}
}

// The replay counts a line the person typed that turned the agent back.
func TestLearnReplay_CountsAPushback(t *testing.T) {
	replayHome(t)
	at := time.Now().UTC().Add(-time.Hour)
	body := replayTranscript("p0", at) + fmt.Sprintf(`{"type":"user","sessionId":"p0","timestamp":%q,"cwd":"/w","origin":{"kind":"human"},"message":{"content":"no, only the first widget"}}`+"\n",
		at.Add(5*time.Second).Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "-w", "p0.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := cmdLearnReplay(nil, &out); err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("  %-18s %d\n", "correction", 1); !strings.Contains(out.String(), want) {
		t.Errorf("missing %q in\n%s", want, out.String())
	}
}

// replayExternalTranscript is a session in which an external server's tool
// failed and another server's tool was then called, on the given day.
func replayExternalTranscript(session string, at time.Time) string {
	rec := func(typ string, off int, body string) string {
		return fmt.Sprintf(`{"type":%q,"sessionId":%q,"timestamp":%q,"cwd":"/w","message":{"content":%s}}`+"\n",
			typ, session, at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), body)
	}
	call := func(id, name string) string {
		return `[{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":{"q":"a"}}]`
	}
	res := func(id, out string, bad bool) string {
		return fmt.Sprintf(`[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":%q}]`, id, bad, out)
	}
	return rec("assistant", 1, call("c1", "mcp__notes__search")) + rec("user", 2, res("c1", "The remote service did not answer this request", true)) +
		rec("assistant", 3, call("c2", "mcp__tracker__get")) + rec("user", 4, res("c2", "ticket 7: open", false))
}

// TestLearnReplay_CountsExternalFailuresApart: three sessions on three days
// in which an external server's tool failed. The key of such a call names no
// tool, so the call to another server's tool read as the same kind of act
// run again, and the failures passed the gate as a candidate (measured on
// 2026-12-22: the first and third of 22 candidates, 65 and 26 episodes). The
// report counts them apart and makes no candidate of them.
func TestLearnReplay_CountsExternalFailuresApart(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	t.Setenv(selfguard.EnvClaudeCode, "")
	proj := filepath.Join(dir, "projects", "-w")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i, h := range []int{1, 26, 50} {
		name := fmt.Sprintf("x%d", i)
		if err := os.WriteFile(filepath.Join(proj, name+".jsonl"), []byte(replayExternalTranscript(name, now.Add(-time.Duration(h)*time.Hour))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := cmdLearnReplay(nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 sessions read; 0 episodes", "0 candidates pass the gate",
		"3 failures of external tools in 3 sessions are counted apart",
		`  3 in 3 sessions: "The remote service did not answer this request"`} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "an external tool call") {
		t.Errorf("the report makes a candidate of an external tool's failure:\n%s", out.String())
	}
}

func TestHD16_LearnReplayReadsRequestedAgents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv(selfguard.EnvClaudeCode, "")

	if _, err := replayArgs([]string{"--agent", "bogus"}); err == nil {
		t.Error("expected error for unknown --agent")
	}
	if _, err := replayArgs([]string{"--score", "f.ndjson", "--agent", "codex"}); err == nil {
		t.Error("expected error for --score combined with --agent")
	}
	if _, err := replayArgs([]string{"--agent"}); err == nil {
		t.Error("expected error for --agent missing value")
	}

	// Write a synthetic Codex rollout JSONL session under $HOME/.codex/sessions/2026/12/24/
	codexDir := filepath.Join(home, ".codex", "sessions", "2026", "12", "24")
	if err := os.MkdirAll(codexDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	codexLine := strings.Join([]string{
		fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"id":"codex-s1","cwd":"/w"}}`, now),
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c1","arguments":"{\"command\":[\"bash\",\"-lc\",\"tool run widgets\"]}"}}`, now),
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call_output","call_id":"c1","output":"Exit code: 1\nError: no such widget"}}`, now),
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"shell","call_id":"c2","arguments":"{\"command\":[\"bash\",\"-lc\",\"tool run widgets\"]}"}}`, now),
		fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call_output","call_id":"c2","output":"Exit code: 0\nok"}}`, now),
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(codexDir, "rollout-codex-s1.jsonl"), []byte(codexLine), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := cmdLearnReplay([]string{"--agent", "codex"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 sessions read") {
		t.Errorf("expected codex session to be read, got:\n%s", out.String())
	}
	out.Reset()
	if err := cmdLearnReplay([]string{"--agent", "all"}, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1 sessions read") {
		t.Errorf("expected --agent all to read codex session, got:\n%s", out.String())
	}
}
