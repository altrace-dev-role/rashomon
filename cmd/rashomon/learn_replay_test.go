package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/learn"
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
	for _, want := range []string{"act_failure", "1 candidates pass the gate", "tool run widgets in the whole repository failed with", "base rate:"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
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

func TestLearnReplay_Arguments(t *testing.T) {
	for _, args := range [][]string{{"--days"}, {"--days", "0"}, {"--days", "x"}, {"--bogus", "1"}, {"--score", "f", "--days", "3"}, {"--score", "f", "--label", "g"}} {
		if _, err := replayArgs(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if o, err := replayArgs([]string{"--days", "3", "--label", "f"}); err != nil || o.days != 3 || o.label != "f" {
		t.Errorf("%+v %v", o, err)
	}
	if o, err := replayArgs([]string{"--propose", "p", "--label", "f"}); err != nil || o.propose != "p" || o.label != "f" {
		t.Errorf("%+v %v", o, err)
	}
	for _, args := range [][]string{{"--propose"}, {"--score", "f", "--propose", "p"}} {
		if _, err := replayArgs(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestLearnReplay_ProposeWritesALessonsFileForImport(t *testing.T) {
	replayHome(t)
	file := filepath.Join(t.TempDir(), "proposals.json")
	var out bytes.Buffer
	if err := cmdLearnReplay([]string{"--propose", file}, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"wrote 1 proposed lessons to " + file, "rashomon learn import " + file, "rashomon learn approve ID"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v; want 0600", fi.Mode().Perm(), err)
	}
	l, err := learn.Open(t.TempDir(), "p", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	added, skipped, err := l.Import(bytes.NewReader(data), time.Now())
	if err != nil || added != 1 || skipped != 0 {
		t.Fatalf("import of\n%s\nadded %d, skipped %d, %v", data, added, skipped, err)
	}
	ls := l.Lessons()[0]
	if !strings.HasPrefix(ls.ID, "ep:act-failure:") || ls.Tier != learn.TierProposed || !strings.HasPrefix(ls.Text, "tool run widgets failed with:") {
		t.Errorf("imported %+v", ls)
	}
	if err := cmdLearnReplay([]string{"--propose", file}, &out); err == nil || !strings.Contains(err.Error(), "exists already") {
		t.Errorf("a second --propose over the file: %v", err)
	}
	if err := cmdLearnReplay([]string{"--propose", file + "2", "--label", file + "2"}, &out); err == nil || !strings.Contains(err.Error(), "two different files") {
		t.Errorf("one file for both: %v", err)
	}
}

func TestLearnReplay_ProposeRefusedInAnAgentSession(t *testing.T) {
	replayHome(t)
	t.Setenv(selfguard.EnvClaudeCode, "1")
	file := filepath.Join(t.TempDir(), "proposals.json")
	if err := cmdLearnReplay([]string{"--propose", file}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "only you can run it") ||
		!strings.Contains(err.Error(), "the proposal file holds") || !strings.Contains(err.Error(), "`rashomon learn replay --propose FILE`") {
		t.Errorf("err = %v", err)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("a file was written")
	}
}
