package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

// mineBase is where these tests keep their homes. The path is the same on every
// run and free of random/high-entropy segments (macOS t.TempDir() uses a
// 29-char random dir; MkdirTemp/PID adds digits) that secretshape flags inside
// marks.json. Its four letters are the checkout's: two running these tests at
// once would each remove the other's folder.
func mineBase(t *testing.T) string {
	t.Helper()
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no source path to name the folder for")
	}
	sum := sha256.Sum256([]byte(here))
	name := []byte("rmine-")
	for _, b := range sum[:4] {
		name = append(name, 'a'+b%16)
	}
	return filepath.Join("/tmp", string(name))
}

// mineSessionIn is replayTranscript for a session that records the directory dir.
func mineSessionIn(t *testing.T, session, dir string, at time.Time) string {
	t.Helper()
	text := strings.ReplaceAll(replayTranscript(session, at), `"cwd":"/w"`, fmt.Sprintf(`"cwd":%q`, dir))
	if !strings.Contains(text, fmt.Sprintf(`"cwd":%q`, dir)) {
		t.Fatal("premise: the transcript records no directory")
	}
	return text
}

// putSession writes text as the session name in the folder Claude Code would
// keep one begun in dir in.
func putSession(t *testing.T, name, dir, text string) {
	t.Helper()
	folder := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", claudeProjectDir(dir))
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, name+".jsonl"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// mineHome is a store, a working directory and a Claude Code config directory
// holding three sessions of this directory's project and one of another's.
func mineHome(t *testing.T) {
	t.Helper()
	base := mineBase(t)
	bodiesHere(t)
	if err := os.RemoveAll(base); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	proj := filepath.Join(base, "project")
	cfg := filepath.Join(base, "claude")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(proj)
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv(selfguard.EnvClaudeCode, "")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cwd = baseline.Key(cwd)
	now := time.Now().UTC()
	for _, c := range []struct {
		dir, name string
		hours     int
	}{{cwd, "s0", 1}, {cwd, "s1", 2}, {cwd, "s2", 30}, {"/elsewhere", "s3", 3}} {
		putSession(t, c.name, c.dir, mineSessionIn(t, c.name, c.dir, now.Add(-time.Duration(c.hours)*time.Hour)))
	}
}

func TestLearnMine_ProposesFromThisProjectsSessionsOnly(t *testing.T) {
	mineHome(t)
	var out bytes.Buffer
	if err := cmdLearnMine(nil, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"3 transcripts: 3 read", "3 new episodes kept", "1 candidates pass the gate: 1 new lessons at proposed", "1 transcripts of other projects were not read"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	code, list, errOut := learnRun(t)
	if code != 0 || !strings.Contains(list, "mined-run.") || !strings.Contains(list, " proposed: 0 fires") {
		t.Errorf("learn: exit %d, stdout %q, stderr %q", code, list, errOut)
	}
	out.Reset()
	if err := cmdLearnMine(nil, &out); err != nil || !strings.Contains(out.String(), "0 new episodes kept") || !strings.Contains(out.String(), "0 new lessons at proposed, 1 there already") {
		t.Errorf("a second run: %v\n%s", err, out.String())
	}
}

func TestLearnMine_RefusedInAnAgentSessionAndKeepsNothing(t *testing.T) {
	mineHome(t)
	t.Setenv(selfguard.EnvClaudeCode, "1")
	code, out, errOut := learnRun(t, "mine")
	if code != exitFail || out != "" || !strings.Contains(errOut, "only you can run it") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	st, err := openStoreForRead()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(st.Root(), "learn")); err == nil {
		t.Error("an agent session's refused mine made learn state")
	}
}

func TestLearnMine_ASessionWithNoStoreMakesNone(t *testing.T) {
	t.Setenv("RASHOMON_HOME", filepath.Join(t.TempDir(), "none"))
	t.Setenv(selfguard.EnvClaudeCode, "")
	var out bytes.Buffer
	if err := cmdLearnMine(nil, &out); err != nil || !strings.Contains(out.String(), "nothing has been recorded here") {
		t.Errorf("%v %q", err, out.String())
	}
}

// widgetFailure is replayTranscript's mistake as Codex keeps it: the session
// and the directory are named on the first line alone.
func widgetFailure(session, cwd string, at time.Time) string {
	rec := func(typ string, off int, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":%q,"payload":%s}`+"\n", at.Add(time.Duration(off)*time.Second).Format(time.RFC3339), typ, payload)
	}
	call := func(id string) string {
		return `{"type":"function_call","name":"exec_command","call_id":"` + id + `","arguments":"{\"cmd\":\"tool run widgets\"}"}`
	}
	return rec("session_meta", 0, fmt.Sprintf(`{"id":%q,"cwd":%q}`, session, cwd)) + rec("response_item", 1, call("c1")) +
		rec("response_item", 2, `{"type":"function_call_output","call_id":"c1","output":"Exit code: 1\nOutput:\nError: no such widget in the registry"}`) +
		rec("response_item", 3, call("c2")) +
		rec("response_item", 4, `{"type":"function_call_output","call_id":"c2","output":"Exit code: 0\nOutput:\nall widgets ran"}`)
}

// brainFailure is the same mistake as Antigravity keeps it: the file names no
// session and no directory, and a file it viewed says whose it is.
func brainFailure(cwd string, at time.Time) string {
	rec := func(n int, body string) string {
		return fmt.Sprintf(`{"step_index":%d,"created_at":%q,"source":"MODEL",%s}`+"\n", n, at.Add(time.Duration(n)*time.Second).Format(time.RFC3339), body)
	}
	call := func(tool, arg, v string) string {
		return fmt.Sprintf(`"type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":%q,"args":{%q:%q}}]`, tool, arg, v)
	}
	run := call("run_command", "CommandLine", "tool run widgets")
	return rec(0, call("view_file", "AbsolutePath", filepath.Join(cwd, "a.txt"))) + rec(1, `"type":"GENERIC","status":"DONE","content":"text"`) +
		rec(2, run) + rec(3, `"type":"GENERIC","status":"DONE","exit_code":1,"content":"Error: no such widget in the registry"`) +
		rec(4, run) + rec(5, `"type":"GENERIC","status":"DONE","exit_code":0,"content":"all widgets ran"`)
}

// agentsMineHome is mineHome with a home folder where Codex keeps one session
// of this project, one of another's and one past the window, and Antigravity
// two of this one. It returns this project's Codex file.
func agentsMineHome(t *testing.T) (codexFile string) {
	t.Helper()
	mineHome(t)
	home := filepath.Join(mineBase(t), "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("HOME", home)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cwd = baseline.Key(cwd)
	now := time.Now().UTC()
	const day, log = ".codex/sessions/2026/12/23/", "/.system_generated/logs/transcript_full.jsonl"
	putFiles(t, home, map[string]string{
		day + "rollout-1.jsonl":              widgetFailure("x1", cwd, now.Add(-4*time.Hour)),
		day + "rollout-2.jsonl":              widgetFailure("x2", "/elsewhere", now.Add(-4*time.Hour)),
		day + "rollout-3.jsonl":              widgetFailure("x3", cwd, now.AddDate(0, 0, -40)),
		".gemini/antigravity/brain/g1" + log: brainFailure(cwd, now.Add(-5*time.Hour)),
		".gemini/antigravity/brain/g2" + log: brainFailure(cwd, now.Add(-50*time.Hour)),
	})
	old := now.AddDate(0, 0, -40)
	if err := os.Chtimes(filepath.Join(home, filepath.FromSlash(day), "rollout-3.jsonl"), old, old); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(home, filepath.FromSlash(day), "rollout-1.jsonl")
}

func mined(t *testing.T, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmdLearnMine(args, &out); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

// Without --agent the other agents' sessions are there and are not read, and
// naming the default changes nothing.
func TestLearnMine_TheDefaultReadsClaudeCodeAlone(t *testing.T) {
	agentsMineHome(t)
	has(t, mined(t), "3 transcripts: 3 read", "3 new episodes kept", "1 transcripts of other projects were not read")
	has(t, mined(t, "--agent", "claude-code"), "3 transcripts: 0 read, 3 with nothing new", "1 transcripts of other projects were not read")
}

// TestLearnMine_AgentReadsWhoseSessionsAreAskedFor: each agent's own sessions
// of this project, and with all, every one, Claude Code's from the directory
// CLAUDE_CONFIG_DIR names. A session past the window is counted and not read,
// and so is another project's, whichever agent kept it (W11-A1-L2).
func TestLearnMine_AgentReadsWhoseSessionsAreAskedFor(t *testing.T) {
	for agent, wants := range map[string][]string{
		"codex": {"1 transcripts: 1 read", "1 new episodes kept", "1 transcripts of other projects were not read",
			"1 transcripts older than that were not read"},
		"gemini": {"2 transcripts: 2 read", "2 new episodes kept"},
		"cursor": {"0 transcripts: 0 read", "0 new episodes kept"},
		"all": {"6 transcripts: 6 read", "6 new episodes kept", "1 new lessons at proposed",
			"2 transcripts of other projects were not read", "1 transcripts older than that were not read"},
	} {
		t.Run(agent, func(t *testing.T) {
			agentsMineHome(t)
			has(t, mined(t, "--agent", agent), wants...)
			has(t, mined(t, "--agent", agent), " 0 read", "0 new episodes kept")
		})
	}
}

// TestLearnMine_SwitchingAgentsPreservesMarks: a run for one agent leaves the
// marks of another's transcripts, so going back to the first reads nothing.
// Break: keep the marks of the run's own transcripts alone. The files are
// under mineBase: a path in t.TempDir's can read as a secret, and
// its mark is then not kept.
func TestLearnMine_SwitchingAgentsPreservesMarks(t *testing.T) {
	agentsMineHome(t)
	has(t, mined(t, "--agent", "claude-code"), "3 transcripts: 3 read", "3 new episodes kept")
	has(t, mined(t, "--agent", "codex"), "1 transcripts: 1 read", "1 new episodes kept")
	has(t, mined(t, "--agent", "claude-code"), "3 transcripts: 0 read, 3 with nothing new", "0 new episodes kept, 0 already kept")
	has(t, mined(t, "--agent", "codex"), "1 transcripts: 0 read, 1 with nothing new", "0 new episodes kept, 0 already kept")
}

// With CLAUDE_CONFIG_DIR unset, all finds Claude Code's under the home folder.
func TestLearnMine_AllFindsClaudeCodeUnderTheHomeFolder(t *testing.T) {
	agentsMineHome(t)
	home := os.Getenv("HOME")
	if err := os.Symlink(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cwd = baseline.Key(cwd)
	p := filepath.Join(home, ".claude", "projects", claudeProjectDir(cwd), "s9.jsonl")
	if err := os.WriteFile(p, []byte(mineSessionIn(t, "s9", "/w", time.Now().UTC())), 0o600); err != nil {
		t.Fatal(err)
	}
	// s9 records another directory, and the X-Ray goes by what is recorded.
	has(t, mined(t, "--agent", "all"), "6 transcripts: 6 read", "6 new episodes kept")
}

// TestLearnMine_AllGoesOnPastAConfigDirectoryItCannotList: where Claude Code's
// sessions cannot be looked for, a run for every agent reads the others' and
// says so; the default run, with nothing else to read, fails. Break: return
// the listing's error whoever was asked for.
func TestLearnMine_AllGoesOnPastAConfigDirectoryItCannotList(t *testing.T) {
	agentsMineHome(t)
	projects := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects")
	if err := os.RemoveAll(projects); err != nil {
		t.Fatal(err)
	}
	// A file where the directory goes: a missing one is no error, only empty.
	if err := os.WriteFile(projects, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	has(t, mined(t, "--agent", "all"), "3 transcripts: 3 read", "3 new episodes kept", "some sessions could not be looked for: ")
	var out bytes.Buffer
	if err := cmdLearnMine(nil, &out); err == nil {
		t.Errorf("the default run passed over the directory it reads:\n%s", out.String())
	}
}

// TestLearnMine_AResumedReadKeepsTheSessionsName: a Codex file names its
// session and directory on its first line, and a later run starts past it.
// Sessions read whole and read in two parts keep the same episodes. Break: hand
// the miner the reader as it is, and the second part's episode is another
// session's.
func TestLearnMine_AResumedReadKeepsTheSessionsName(t *testing.T) {
	p := agentsMineHome(t)
	whole, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	// Past the look-back, so nothing the second run reads names the session.
	const said = `{"timestamp":"","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"text":"on it"}]}}` + "\n"
	first, rest, _ := strings.Cut(string(whole), "\n")
	begun := first + "\n" + strings.Repeat(said, 250)
	if err := os.WriteFile(p, []byte(begun), 0o600); err != nil {
		t.Fatal(err)
	}
	has(t, mined(t, "--agent", "codex"), "1 read", "0 new episodes kept")
	if err := os.WriteFile(p, []byte(begun+rest), 0o600); err != nil {
		t.Fatal(err)
	}
	has(t, mined(t, "--agent", "codex"), "1 read", "1 new episodes kept")
	st, err := openStoreForRead()
	if err != nil {
		t.Fatal(err)
	}
	kept, err := filepath.Glob(filepath.Join(st.Root(), "learn", "*", "episodes.ndjson"))
	if err != nil || len(kept) != 1 {
		t.Fatalf("premise: episode files %v, %v", kept, err)
	}
	rows, err := os.ReadFile(kept[0])
	if err != nil || !strings.Contains(string(rows), `"session":"x1"`) {
		t.Errorf("the episode is not of session x1: %v\n%s", err, rows)
	}
	// Read again from its beginning, the same episode is known.
	old := time.Now().Add(-24 * time.Hour)
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	has(t, mined(t, "--agent", "codex"), "0 new episodes kept, 1 already kept")
}

func TestLearnMine_ASessionIsNamedByItsPathWhereItsFileNamesNone(t *testing.T) {
	for path, want := range map[string]string{
		"/h/.gemini/antigravity/brain/g1/.system_generated/logs/transcript_full.jsonl": "g1",
		"/h/.cursor/projects/w/agent-transcripts/c1.jsonl":                             "c1",
		"/h/.cursor/projects/w/agent-transcripts/c1/c1.jsonl":                          "c1",
	} {
		if got := pathSession(path); got != want {
			t.Errorf("%s: session %q, want %q", path, got, want)
		}
	}
}

func TestLearnMine_Arguments(t *testing.T) {
	for _, args := range [][]string{{"--days"}, {"--days", "0"}, {"--budget", "x"}, {"--budget", "-1s"}, {"--bogus", "1"}, {"3"},
		{"--agent"}, {"--agent", ""}, {"--agent", "Codex"}, {"--agent", "other"}} {
		if _, err := mineArgs(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	for _, r := range append(readers.All(), readers.Reader{Agent: mineAll}) {
		if o, err := mineArgs([]string{"--agent", r.Agent, "--days", "3"}); err != nil || o.agent != r.Agent || o.days != 3 {
			t.Errorf("--agent %s: %+v %v", r.Agent, o, err)
		}
	}
	if o, err := mineArgs(nil); err != nil || o.agent != "claude-code" {
		t.Errorf("the default: %+v %v", o, err)
	}
	if _, err := mineArgs([]string{"--agent", "other"}); err == nil || !strings.Contains(err.Error(), "claude-code, codex, cursor, gemini or all") {
		t.Errorf("a refusal names what it takes: %v", err)
	}
	if o, err := mineArgs([]string{"--days", "3", "--budget", "2s"}); err != nil || o.days != 3 || o.budget != 2*time.Second {
		t.Errorf("%+v %v", o, err)
	}
	if got := claudeProjectDir("/Users/a.b/c_d"); got != fmt.Sprint("-Users-a-b-c-d") {
		t.Errorf("project dir %q", got)
	}
	if o, err := mineArgs([]string{"--mode", "corrective"}); err != nil || o.mode != "corrective" {
		t.Errorf("--mode corrective: %+v %v", o, err)
	}
	if o, err := mineArgs(nil); err != nil || o.mode != "preventive" {
		t.Errorf("default mode: %+v %v", o, err)
	}
	if _, err := mineArgs([]string{"--mode", "invalid"}); err == nil {
		t.Errorf("--mode invalid accepted")
	}
}
