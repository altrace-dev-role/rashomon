package xray

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/readers"
)

// dashes is the folder name an agent makes of a directory.
func dashes(dir string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '-'
	}, dir)
}

// agentsHome is a home folder holding files, their names under it.
func agentsHome(t *testing.T, files map[string]string) string {
	t.Helper()
	return project(t, files)
}

// found is the files Discover lists for root, named below home.
func found(t *testing.T, home, root string) []string {
	t.Helper()
	in, err := Discover(home, root, Query{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range in.Files {
		rel, err := filepath.Rel(home, f.Path)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f.Reader.Agent+" "+filepath.ToSlash(rel))
	}
	return out
}

const (
	claudeOf = `{"type":"user","sessionId":"s1","cwd":%q,"message":{"role":"user","content":"fix it"}}` + "\n"
	codexOf  = `{"timestamp":"2026-12-22T10:00:00.000Z","type":"session_meta","payload":{"id":"s2","cwd":%q}}` + "\n" +
		`{"timestamp":"2026-12-22T10:00:01.000Z","type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c1","arguments":"{\"cmd\":\"make\"}"}}` + "\n"
	cursorOf = `{"role":"assistant","message":{"content":[{"type":"tool_use","name":"Read","input":{"path":%q}}]}}` + "\n"
	geminiOf = `{"step_index":0,"created_at":"2026-12-22T10:00:00Z","source":"MODEL","type":"PLANNER_RESPONSE","status":"DONE","tool_calls":[{"name":"view_file","args":{"AbsolutePath":%q}}]}` + "\n"
)

// Every agent's sessions of a repository are read, each under its agent's
// name. Two agents record no directory: a session of theirs is tied to the
// repository by a path it named, or by the agent's own folder for it.
func TestTheSessionsOfEveryAgentAreRead(t *testing.T) {
	const gem, cur = ".gemini/antigravity/brain/", ".cursor/projects/w-app/agent-transcripts/"
	const log = "/.system_generated/logs/transcript_full.jsonl"
	home := agentsHome(t, map[string]string{
		".claude/projects/-w-app/a.jsonl":            fmt.Sprintf(claudeOf, "/w/app"),
		".codex/sessions/2026/12/22/rollout-1.jsonl": fmt.Sprintf(codexOf, "/w/app/api"),
		".codex/sessions/2026/12/22/rollout-2.jsonl": fmt.Sprintf(codexOf, "/w/other"),
		cur + "c.jsonl": fmt.Sprintf(cursorOf, "/w/app/api/x.py"),
		cur + "d.jsonl": fmt.Sprintf(cursorOf, "notes.txt"),
		".cursor/projects/w-app-old/agent-transcripts/e.jsonl": fmt.Sprintf(cursorOf, "notes.txt"),
		gem + "f" + log: fmt.Sprintf(geminiOf, "/w/app/web/y.py"),
		gem + "g" + log: fmt.Sprintf(geminiOf, "/w/other/y.py"),
	})
	want := []string{
		"claude-code .claude/projects/-w-app/a.jsonl",
		"codex .codex/sessions/2026/12/22/rollout-1.jsonl",
		"cursor " + cur + "c.jsonl", "cursor " + cur + "d.jsonl",
		"gemini " + gem + "f" + log,
	}
	if got := found(t, home, "/w/app"); !slices.Equal(got, want) {
		t.Fatalf("found\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	in, err := Discover(home, "/w/app", Query{})
	if err != nil {
		t.Fatal(err)
	}
	if in.Others != 3 || in.Stale != 0 || in.Unread != 0 {
		t.Errorf("left out %d of others, %d stale, %d unread; want the 3 of other projects", in.Others, in.Stale, in.Unread)
	}
	ss, unread := LoadSessions(in.Files)
	if unread != 0 {
		t.Errorf("%d unread", unread)
	}
	m := BuildModel("/w/app", ss, unread, Graph{}, time.Now(), false)
	if want := []Agent{{"cursor", 2}, {"claude-code", 1}, {"codex", 1}, {"gemini", 1}}; !slices.Equal(m.Agents, want) {
		t.Errorf("agents = %v, want %v", m.Agents, want)
	}
	for _, s := range ss {
		if s.Root == "" {
			t.Errorf("%s belongs to no directory", s.Path)
		}
	}
}

// A file named by hand is read as the agent's whose steps it holds.
func TestAFolderOfTranscriptsIsReadByWhatEachHolds(t *testing.T) {
	dir := agentsHome(t, map[string]string{
		"a.jsonl": fmt.Sprintf(claudeOf, "/w"), "b.jsonl": fmt.Sprintf(codexOf, "/w"),
		"c.jsonl": fmt.Sprintf(cursorOf, "/w/x"), "d.jsonl": fmt.Sprintf(geminiOf, "/w/x"),
	})
	files, err := Transcripts(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, f.Reader.Agent)
	}
	if want := []string{"claude-code", "codex", "cursor", "gemini"}; !slices.Equal(got, want) {
		t.Errorf("read as %v, want %v", got, want)
	}
}

// One compaction is one, however many reports of it a session's file holds and
// however many files hold the session: a resumed one repeats its parent's.
func TestACompactionIsCountedOnce(t *testing.T) {
	const compacted = `{"timestamp":"2026-12-22T10:05:00.000Z","type":"compacted","payload":{"message":"so far"}}` + "\n" +
		`{"timestamp":"2026-12-22T10:05:00.100Z","type":"event_msg","payload":{"type":"context_compacted"}}` + "\n"
	const boundary = `{"type":"system","subtype":"compact_boundary","timestamp":"2026-12-22T11:00:00Z","cwd":"/w","sessionId":"s1"}` + "\n" +
		`{"type":"user","isCompactSummary":true,"timestamp":"2026-12-22T11:00:01Z","cwd":"/w","sessionId":"s1","message":{"role":"user","content":"so far"}}` + "\n"
	dir := agentsHome(t, map[string]string{
		"codex.jsonl":   fmt.Sprintf(codexOf, "/w") + compacted,
		"parent.jsonl":  fmt.Sprintf(claudeOf, "/w") + boundary,
		"resumed.jsonl": fmt.Sprintf(claudeOf, "/w") + boundary + strings.ReplaceAll(boundary, "T11:", "T12:"),
	})
	files, err := Transcripts(dir)
	if err != nil {
		t.Fatal(err)
	}
	ss, _ := LoadSessions(files)
	var each []int
	for _, s := range ss {
		each = append(each, len(s.Cuts))
	}
	if want := []int{1, 1, 2}; !slices.Equal(each, want) {
		t.Fatalf("premise: compactions by file %v, want %v", each, want)
	}
	if got := MeasureAmnesia(ss).Compactions; got != 3 {
		t.Errorf("%d compactions, want 3: one of Codex's, two of the resumed session", got)
	}
	if len(ss[2].Cuts) != 2 {
		t.Error("counting changed the session it counted")
	}
	unstamped := Session{Cuts: []Cut{{Line: 1, Text: "x"}, {Line: 9, Text: "x"}}}
	if got := MeasureAmnesia([]Session{unstamped}).Compactions; got != 2 {
		t.Errorf("%d compactions with no stamp, want 2: nothing says they are one", got)
	}
}

// A tool an external server provides fails for reasons no session tells. Its
// failures are counted by themselves and are no mistake of the agent's.
func TestAnExternalToolsFailuresAreCountedApart(t *testing.T) {
	ext := episode.Episode{Key: episode.Key{Kind: episode.ActFailure, Act: episode.ActSig{Class: trace.ActExternal}}, Template: "boom"}
	m := FindMistakes([]Session{{Path: "a", External: []episode.Episode{ext, ext}}, {Path: "b", External: []episode.Episode{ext}}})
	if m.External != 3 || m.Failures != 0 || m.OneOff != 0 || len(m.List) != 0 {
		t.Errorf("external %d, failures %d, one-off %d, listed %d; want 3, 0, 0, 0", m.External, m.Failures, m.OneOff, len(m.List))
	}
}

// The split is made where a session is read: a failed call of a server's tool,
// sent again and answered, is among the external ones and not the agent's own.
func TestAnExternalFailureOfASessionIsKeptApart(t *testing.T) {
	call := func(id string, failed bool) string {
		return fmt.Sprintf(`{"type":"assistant","sessionId":"s1","cwd":"/w","message":{"role":"assistant","content":[{"type":"tool_use","id":%q,"name":"mcp__crm__find","input":{"q":"x"}}]}}`+"\n"+
			`{"type":"user","sessionId":"s1","cwd":"/w","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":%q,"is_error":%t,"content":"boom"}]}}`+"\n", id, id, failed)
	}
	dir := agentsHome(t, map[string]string{"a.jsonl": fmt.Sprintf(claudeOf, "/w") + call("c1", true) + call("c2", false)})
	files, err := Transcripts(dir)
	if err != nil {
		t.Fatal(err)
	}
	ss, _ := LoadSessions(files)
	if len(ss) != 1 || len(ss[0].External) != 1 || len(ss[0].Episodes) != 0 {
		t.Errorf("read %+v, want one external failure and none of the agent's", ss)
	}
}

// A line the person typed to turn the agent back is a correction of the
// session, named as what it was: they refused no call.
func TestAPushbackIsACorrectionAndNoRefusal(t *testing.T) {
	const pushed = `{"type":"assistant","sessionId":"s1","cwd":"/w","message":{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"Edit","input":{"file_path":"/w/a.txt","old_string":"a","new_string":"b"}}]}}` + "\n" +
		`{"type":"user","sessionId":"s1","cwd":"/w","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","content":"ok"}]}}` + "\n" +
		`{"type":"user","sessionId":"s1","cwd":"/w","origin":{"kind":"human"},"message":{"role":"user","content":"no, keep it as it was"}}` + "\n"
	files, err := Transcripts(agentsHome(t, map[string]string{"a.jsonl": pushed, "b.jsonl": pushed}))
	if err != nil {
		t.Fatal(err)
	}
	ss, _ := LoadSessions(files)
	m := FindMistakes(ss)
	if m.Stops != 2 || len(m.List) != 1 || m.List[0].Title != "You turned the agent back after a file edit" {
		t.Errorf("%d stops, listed %+v; want the two pushbacks as one mistake", m.Stops, m.List)
	}
}

// A zero is said only where the graph records what depends on what: a unit of
// a language it holds no call in stays unknown beside one it does.
func TestDependentsAreUnknownInALanguageWithNoCalls(t *testing.T) {
	rev := graph.RevCommit("c1")
	st := graph.NewStore()
	for _, id := range []graph.ID{graph.UnitID("go", "a"), graph.UnitID("go", "b"), graph.UnitID("ruby", "r")} {
		st.AssertNode(graph.Node{ID: id, Rev: rev})
	}
	st.AssertEdge(graph.Edge{Src: graph.UnitID("go", "b"), Pred: graph.Imports, Dst: graph.UnitID("go", "a"), Rev: rev})
	edit := func(p string) trace.Step {
		return trace.Step{Call: &trace.CallStep{Changes: []trace.Change{{Path: "/w/" + p}}}}
	}
	got := map[string]int{}
	for _, h := range FindHotspots(st, rev, []Session{{Path: "s", Root: "/w", Steps: []trace.Step{edit("b/x"), edit("r/x")}}}) {
		got[h.Unit] = h.G.Dependents
	}
	if got["a"] != 1 || got["b"] != 0 || got["r"] != -1 {
		t.Errorf("dependents = %v, want a 1, b 0 and r -1 (unknown)", got)
	}
}

// With no session to read the command still draws the code, and says so.
func TestNoSessionIsNoFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := project(t, map[string]string{"go.mod": "module sample\n", "a.go": "package sample\n"})
	out := filepath.Join(t.TempDir(), "x.html")
	var stdout, stderr bytes.Buffer
	if err := Run([]string{"--root", root, "--out", out}, &stdout, &stderr); err != nil {
		t.Fatalf("%v: %s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "No coding agent's session was found") {
		t.Errorf("said %q", stdout.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}
}

// TestASessionThatBreaksAReaderCostsThatSession: a reader that panics on one
// file leaves the others read and the file counted as unread. Break: start the
// worker with a go statement, and one odd transcript ends the command.
func TestASessionThatBreaksAReaderCostsThatSession(t *testing.T) {
	p := filepath.Join(t.TempDir(), "s.jsonl")
	if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reads := func(fn func(func(trace.Step))) File {
		return File{Path: p, Reader: readers.Reader{Agent: "a", Read: func(_ io.Reader, each func(trace.Step)) (int, error) {
			fn(each)
			return 0, nil
		}}}
	}
	one := func(each func(trace.Step)) { each(trace.Step{Kind: trace.Said, Text: "go"}) }
	ss, unread := LoadSessions([]File{reads(one), reads(func(func(trace.Step)) { panic("odd") }), reads(one)})
	if len(ss) != 2 || unread != 1 {
		t.Errorf("%d sessions read and %d unread, want 2 and 1", len(ss), unread)
	}
}
