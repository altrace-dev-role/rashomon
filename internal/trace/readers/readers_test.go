package readers

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hookio/codex"
	"github.com/altrace-dev-role/rashomon/internal/hookio/cursor"
	"github.com/altrace-dev-role/rashomon/internal/hookio/gemini"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

const (
	claudeFile = ".claude/projects/-w/0a.jsonl"
	claudeText = `{"type":"user","sessionId":"s1","cwd":"/w","message":{"role":"user","content":"fix it"}}
{"type":"assistant","sessionId":"s1","cwd":"/w","message":{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":"make claude"}}]}}
`
	codexFile = ".codex/sessions/2026/12/22/rollout-2026-12-22T10-00-00-0b.jsonl"
	codexText = `{"timestamp":"2026-12-22T10:00:00.000Z","type":"session_meta","payload":{"id":"s2","cwd":"/w"}}
{"timestamp":"2026-12-22T10:00:01.000Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c1","arguments":"{\"cmd\":\"make codex\"}"}}
`
	cursorText = `{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Shell","input":{"command":"make cursor"}}]}}
`
	geminiText = `{"step_index":0,"created_at":"2026-12-22T10:00:00Z","source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"run_command","args":{"CommandLine":"make gemini"}}]}
`
)

// home is a home folder that holds files.
func home(t *testing.T, files map[string]string) string {
	t.Helper()
	// A name that a pattern would read as a set of letters.
	dir := filepath.Join(t.TempDir(), "h[ab]")
	for name, text := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// session is one session as a caller that names no agent sees it.
type session struct{ agent, file, ran string }

func sessions(t *testing.T, dir string) []session {
	t.Helper()
	var out []session
	for _, r := range All() {
		files, err := r.Sessions(dir)
		if err != nil {
			t.Fatalf("%s: %v", r.Agent, err)
		}
		for _, name := range files {
			f, err := os.Open(name)
			if err != nil {
				t.Fatal(err)
			}
			rel, err := filepath.Rel(dir, name)
			if err != nil {
				t.Fatal(err)
			}
			s := session{agent: r.Agent, file: filepath.ToSlash(rel)}
			skipped, err := r.Read(f, func(st trace.Step) {
				if st.Kind == trace.Call && st.Call.Class == trace.ActExec {
					s.ran += st.Call.Command
				}
			})
			if err != nil || skipped != 0 {
				t.Errorf("%s: skipped %d, %v", name, skipped, err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
	}
	return out
}

// TestReaders_TwoAgentsInOneHome: a caller lists and reads the sessions of two
// agents, each under its agent's name and with what it ran, and the agents that
// are not installed cost it nothing.
func TestReaders_TwoAgentsInOneHome(t *testing.T) {
	got := sessions(t, home(t, map[string]string{claudeFile: claudeText, codexFile: codexText}))
	want := []session{{"claude-code", claudeFile, "make claude"}, {"codex", codexFile, "make codex"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sessions = %+v\nwant       %+v", got, want)
	}
}

// TestReaders_ASessionIsListedOnce: beside its sessions an agent keeps second
// copies, subagents' records and other people's files, and none is a session.
func TestReaders_ASessionIsListedOnce(t *testing.T) {
	const logs = "/brain/0d/.system_generated/logs/"
	want := []session{
		{"claude-code", claudeFile, "make claude"},
		{"codex", codexFile, "make codex"},
		{"cursor", ".cursor/projects/w/agent-transcripts/0c.jsonl", "make cursor"},
		{"cursor", ".cursor/projects/w/agent-transcripts/0e/0e.jsonl", "make cursor"},
		{"gemini", ".gemini/antigravity" + logs + "transcript_full.jsonl", "make gemini"},
		{"gemini", ".gemini/antigravity-cli" + logs + "transcript_full.jsonl", "make gemini"},
		{"gemini", ".gemini/antigravity-ide" + logs + "transcript_full.jsonl", "make gemini"},
	}
	text := map[string]string{"claude-code": claudeText, "codex": codexText, "cursor": cursorText, "gemini": geminiText}
	files := map[string]string{
		".claude/projects/-w/0a/subagents/agent-1.jsonl":               claudeText,
		".claude/projects/-w/notes.txt":                                "x",
		".claude/history.jsonl":                                        "{}",
		".codex/sessions/2026/12/22/other.jsonl":                       codexText,
		".codex/history.jsonl":                                         "{}",
		".cursor/projects/w/agent-transcripts/0e/subagents/s1.jsonl":   cursorText,
		".cursor/projects/w/other/0f.jsonl":                            cursorText,
		".gemini/antigravity" + logs + "transcript.jsonl":              geminiText,
		".gemini/antigravity/brain/0d/scratch/transcript_full.jsonl":   geminiText,
		".gemini/antigravity-backup" + logs + "transcript_full.jsonl":  geminiText,
		".gemini/antigravity/brain/0d/.system_generated/logs/chunks/x": "x",
	}
	for _, s := range want {
		files[s.file] = text[s.agent]
	}
	if got := sessions(t, home(t, files)); !reflect.DeepEqual(got, want) {
		t.Errorf("sessions = %+v\nwant       %+v", got, want)
	}
}

// TestReaders_NoHomeNoSessions: a home with no agent in it has no session, and
// that is no error.
func TestReaders_NoHomeNoSessions(t *testing.T) {
	if n := len(All()); n != 4 {
		t.Fatalf("%d readers, want 4", n)
	}
	if got := sessions(t, filepath.Join(t.TempDir(), "gone")); got != nil {
		t.Errorf("sessions = %+v, want none", got)
	}
}

// TestReaders_AFolderThatDoesNotOpenIsSaid: sessions that could not be looked
// for are not sessions that are not there, and cost no other folder its own.
func TestReaders_AFolderThatDoesNotOpenIsSaid(t *testing.T) {
	const cli = ".gemini/antigravity-cli/brain/0d/.system_generated/logs/transcript_full.jsonl"
	dir := home(t, map[string]string{".gemini/antigravity/brain": "a file and no folder", cli: geminiText})
	for _, r := range All() {
		got, err := r.Sessions(dir)
		if r.Agent != gemini.Name {
			if err != nil || got != nil {
				t.Errorf("%s: sessions %q, %v; want none and no error", r.Agent, got, err)
			}
			continue
		}
		if want := []string{filepath.Join(dir, filepath.FromSlash(cli))}; err == nil || !reflect.DeepEqual(got, want) {
			t.Errorf("sessions %q, %v; want %q and an error", got, err, want)
		}
	}
}

// TestReaders_NamesAreTheHooks: a session read from its file and the same
// session told by its hooks are the same agent's.
func TestReaders_NamesAreTheHooks(t *testing.T) {
	var got []string
	for _, r := range All() {
		got = append(got, r.Agent)
	}
	// Claude Code's events have no adapter of their own yet: its name is the
	// one internal/events writes.
	if want := []string{"claude-code", codex.Name, cursor.Name, gemini.Name}; !reflect.DeepEqual(got, want) {
		t.Errorf("agents = %s, want %s", strings.Join(got, " "), strings.Join(want, " "))
	}
}

// TestReaders_AFolderNamesTheDirectoryItIsFor: an agent that keeps a
// directory's sessions in a folder named for it names the folder of dir its
// own, and one of a directory below dir as one that could be. An agent whose
// folders say nothing could hold either.
func TestReaders_AFolderNamesTheDirectoryItIsFor(t *testing.T) {
	type answer struct{ own, below bool }
	at := map[string][3]string{
		"claude-code": {".claude/projects/-w-app/s.jsonl", ".claude/projects/-w-app-api/s.jsonl", ".claude/projects/-w-apple/s.jsonl"},
		"cursor":      {".cursor/projects/w-app/agent-transcripts/s.jsonl", ".cursor/projects/w-app-api/agent-transcripts/s.jsonl", ".cursor/projects/w-apple/agent-transcripts/s.jsonl"},
		"codex":       {".codex/sessions/2026/12/22/rollout-1.jsonl", ".codex/sessions/2026/12/22/rollout-1.jsonl", ".codex/sessions/2026/12/22/rollout-1.jsonl"},
		"gemini":      {".gemini/antigravity/brain/0d/x", ".gemini/antigravity/brain/0d/x", ".gemini/antigravity/brain/0d/x"},
	}
	named := [3]answer{{own: true}, {below: true}, {}}
	silent := [3]answer{{below: true}, {below: true}, {below: true}}
	for _, r := range All() {
		want := silent
		if r.folder != nil {
			want = named
		}
		for i, file := range at[r.Agent] {
			own, below := r.Named("/h", filepath.Join("/h", file), "/w/app")
			if got := (answer{own, below}); got != want[i] {
				t.Errorf("%s: %s of /w/app is %+v, want %+v", r.Agent, file, got, want[i])
			}
		}
	}
}
