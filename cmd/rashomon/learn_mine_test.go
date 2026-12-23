package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
)

// mineHome is a store, a working directory and a Claude Code config directory
// holding three sessions of this directory's project and one of another's.
func mineHome(t *testing.T) {
	t.Helper()
	bodiesHere(t)
	cfg, err := os.MkdirTemp("/tmp", "c")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(cfg) })
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	t.Setenv(selfguard.EnvClaudeCode, "")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cwd = baseline.Key(cwd)
	now := time.Now().UTC()
	for _, c := range []struct {
		proj, name string
		hours      int
	}{{claudeProjectDir(cwd), "s0", 1}, {claudeProjectDir(cwd), "s1", 2}, {claudeProjectDir(cwd), "s2", 30}, {"-elsewhere", "s3", 3}} {
		dir := filepath.Join(cfg, "projects", c.proj)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.name+".jsonl"), []byte(replayTranscript(c.name, now.Add(-time.Duration(c.hours)*time.Hour))), 0o600); err != nil {
			t.Fatal(err)
		}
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
	if code != 0 || !strings.Contains(list, "mined-tool-run-widgets-") || !strings.Contains(list, " proposed: 0 fires") {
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

func TestLearnMine_Arguments(t *testing.T) {
	for _, args := range [][]string{{"--days"}, {"--days", "0"}, {"--budget", "x"}, {"--budget", "-1s"}, {"--bogus", "1"}, {"3"}} {
		if _, err := mineArgs(args); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
	if o, err := mineArgs([]string{"--days", "3", "--budget", "2s"}); err != nil || o.days != 3 || o.budget != 2*time.Second {
		t.Errorf("%+v %v", o, err)
	}
	if got := claudeProjectDir("/Users/a.b/c_d"); got != fmt.Sprint("-Users-a-b-c-d") {
		t.Errorf("project dir %q", got)
	}
}
