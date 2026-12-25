package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestAGMS1_AnAgentCannotMarkAStoreInUseAsALab: the lab marker has a
// repository's settings count and no verb takes it away, so `measure
// --prepare` on this process's store, however it is spelled, or on a folder
// that holds anything is refused in an agent session and after a recent call,
// and changes nothing. A scratch folder, empty or not there, is marked for an
// agent too. Break: no guard, and an agent turns off the notes it is given.
func TestAGMS1_AnAgentCannotMarkAStoreInUseAsALab(t *testing.T) {
	root, cfg, _ := agentHere(t)
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "notes.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	refused := [][]string{{"measure", "--prepare"}, {"measure", "--prepare", "--home", root},
		{"measure", "--prepare", "--home", link}, {"measure", "--prepare", "--home", other}}
	before := treeState(t, root, cfg, other)
	t.Setenv("CLAUDECODE", "1")
	for _, args := range refused {
		var stdout, stderr bytes.Buffer
		if code := run(args, nil, &stdout, &stderr); code != exitFail || stdout.Len() != 0 {
			t.Errorf("%q in an agent session: exit %d, stdout %q", args, code, stdout.String())
		}
		wantRefusal(t, strings.Join(args, " "), stderr.String(), strings.Join(args, " "), "written")
	}
	scratch := t.TempDir()
	for _, dir := range []string{scratch, filepath.Join(scratch, "not", "there")} {
		// The second is a folder of its own, under one the first has marked.
		var stdout, stderr bytes.Buffer
		if code := run([]string{"measure", "--prepare", "--home", dir}, nil, &stdout, &stderr); code != exitOK {
			t.Errorf("--home %s in an agent session: exit %d, %s", dir, code, stderr.String())
		}
		if _, err := os.Stat(filepath.Join(dir, store.FileLab)); err != nil {
			t.Errorf("--home %s left no marker: %v", dir, err)
		}
	}
	t.Setenv("CLAUDECODE", "")
	declareRashomon(t, root, time.Now())
	during := treeState(t, root, cfg, other)
	for _, args := range refused {
		var stdout, stderr bytes.Buffer
		code := run(args, nil, &stdout, &stderr)
		if want := recentRefusal(strings.Join(args, " "), "written"); code != exitFail || !strings.Contains(stderr.String(), want) {
			t.Errorf("%q after a recent call: exit %d, %q; want %q", args, code, stderr.String(), want)
		}
	}
	if after := treeState(t, root, cfg, other); after != during || !strings.Contains(before, "notes.txt") {
		t.Errorf("a refused command changed a store:\n%s\nwas:\n%s", after, during)
	}
	for _, dir := range []string{root, other} {
		if _, err := os.Stat(filepath.Join(dir, store.FileLab)); err == nil {
			t.Errorf("%s is marked as a lab", dir)
		}
	}
}

// TestMeasure_PrepareIsThePersonsOnAStoreTheyHave: with no agent about, the
// command marks the store as it always did.
func TestMeasure_PrepareIsThePersonsOnAStoreTheyHave(t *testing.T) {
	root, _, _ := agentHere(t)
	var out bytes.Buffer
	if code := run([]string{"measure", "--prepare"}, nil, &out, &out); code != exitOK {
		t.Fatalf("exit %d, %s", code, out.String())
	}
	if _, err := os.Stat(filepath.Join(root, store.FileLab)); err != nil {
		t.Errorf("no marker: %v", err)
	}
}
