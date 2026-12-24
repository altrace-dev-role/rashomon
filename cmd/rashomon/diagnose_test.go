package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/diagnose"
)

// diagnosed is a home with three sessions of a project: two in which a person
// refused the same command, and one that ran clean. It is the working
// directory, and no agent signal is set.
func diagnosed(t *testing.T) (home, dir string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(home, "github.com", "acme", "secret")
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("RASHOMON_HOME", filepath.Join(home, "state"))
	t.Setenv("CLAUDECODE", "")
	t.Chdir(dir)
	folder := filepath.Join(home, ".claude", "projects", claudeProjectDir(dir))
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(-time.Hour).UTC()
	const no = "The user doesn't want to proceed with this tool use. The tool use was rejected."
	for i, c := range []struct {
		cmd, out string
		bad      bool
	}{{"deploy push shop", no, true}, {"deploy push shop", no, true}, {"deploy status", "ok", false}} {
		id := fmt.Sprintf("0000000%d-aaaa-4aaa-8aaa-aaaaaaaaaaaa", i)
		stamp := at.Add(time.Duration(i) * time.Minute).Format(time.RFC3339Nano)
		lines := fmt.Sprintf(`{"type":"assistant","sessionId":%q,"cwd":%q,"timestamp":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":"c1","name":"Bash","input":{"command":%q}}]}}`+"\n", id, dir, stamp, c.cmd) +
			fmt.Sprintf(`{"type":"user","sessionId":%q,"cwd":%q,"timestamp":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"c1","is_error":%t,"content":%q}]}}`+"\n", id, dir, stamp, c.bad, c.out)
		if err := os.WriteFile(filepath.Join(folder, id+".jsonl"), []byte(lines), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, dir
}

// With no setup and no store, the verb reads the sessions, says what to change
// and leaves every folder as it was.
func TestDiagnose_NeedsNoSetupAndWritesNothing(t *testing.T) {
	home, _ := diagnosed(t)
	before := treeState(t, home)
	out, errs, code := said(t, "diagnose")
	if code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	has(t, out, "3 sessions read, 1 clean", "(boundary_policy): 1", "preview: catches 2 past failures, 0 false blocks across 1 clean session")

	out, errs, code = said(t, "diagnose", "--json", "--redact", "--days", "7")
	var rep diagnose.Report
	if err := json.Unmarshal([]byte(out), &rep); err != nil || code != 0 {
		t.Fatalf("code %d, %v: %s", code, err, errs)
	}
	if rep.Schema != 1 || rep.WindowDays != 7 || len(rep.Clusters) != 1 || strings.Contains(out, home) || strings.Contains(out, "github.com") {
		t.Errorf("schema %d, %d days, %d clusters\n%s", rep.Schema, rep.WindowDays, len(rep.Clusters), out)
	}
	if treeState(t, home) != before {
		t.Error("a question wrote a file")
	}
}

func TestDiagnose_ReadsTheProjectItIsGiven(t *testing.T) {
	_, dir := diagnosed(t)
	t.Chdir(t.TempDir())
	out, _, _ := said(t, "diagnose")
	has(t, out, "0 sessions read", "No agent session of this project was found in the window.")
	out, _, _ = said(t, "diagnose", "--project", dir)
	has(t, out, "3 sessions read")
}

// An agent may read the diagnosis, and may not write the drafts of the rules
// it is held to.
func TestDiagnose_AnAgentReadsAndDoesNotWriteThePack(t *testing.T) {
	home, dir := diagnosed(t)
	pack := filepath.Join(dir, "pack")
	before := treeState(t, home)
	t.Setenv("CLAUDECODE", "1")
	_, errs, code := said(t, "diagnose", "--out-pack", pack)
	if code == 0 {
		t.Error("an agent session wrote a pack")
	}
	wantRefusal(t, "diagnose --out-pack", errs, "diagnose --out-pack", "written")
	if treeState(t, home) != before {
		t.Error("the refusal left a file")
	}
	if out, _, code := said(t, "diagnose"); code != 0 || !strings.Contains(out, "3 sessions read") {
		t.Errorf("an agent could not read it: code %d", code)
	}

	t.Setenv("CLAUDECODE", "")
	out, errs, code := said(t, "diagnose", "--out-pack", pack)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errs)
	}
	has(t, out, "none applies until you move it into place")
	b, err := os.ReadFile(filepath.Join(pack, filepath.FromSlash(diagnose.PackSpec)))
	if err != nil || !strings.Contains(string(b), `"forbid_command"`) {
		t.Errorf("the draft: %v\n%s", err, b)
	}
	if _, _, code = said(t, "diagnose", "--out-pack", pack); code == 0 {
		t.Error("a second pack went over the first")
	}
}

func TestDiagnose_RefusesWhatItCannotRead(t *testing.T) {
	diagnosed(t)
	for _, args := range [][]string{{"--days"}, {"--days", "0"}, {"--days", "x"}, {"--days", "99999"}, {"--out-pack", ""}, {"--bogus"}, {"here"}, {"--project", "absent"}} {
		if out, errs, code := said(t, append([]string{"diagnose"}, args...)...); code == 0 || out != "" || errs == "" {
			t.Errorf("%v: code %d, stdout %q, stderr %q", args, code, out, errs)
		}
	}
	out, _, _ := said(t, "diagnose", "--help")
	has(t, out, "rashomon diagnose [--days 30] [--project DIR] [--json] [--redact]", "--out-pack")
}
