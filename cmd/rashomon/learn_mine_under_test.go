package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
)

// TestLearnMine_ASessionBegunBelowTheProjectIsItsOwn: Claude Code names a
// session's folder for the directory it began in, so one begun in a directory
// of the project is under another name; the directory it records says whose it
// is. A sibling whose name begins as the project's does is another project.
// Break: take the folder's prefix as the answer, and project-2 is mined here.
func TestLearnMine_ASessionBegunBelowTheProjectIsItsOwn(t *testing.T) {
	mineHome(t)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	cwd = baseline.Key(cwd)
	for name, dir := range map[string]string{"below": filepath.Join(cwd, "sub"), "sibling": cwd + "-2"} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		folder := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", claudeProjectDir(dir))
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(replayTranscript(name, time.Now().UTC().Add(-time.Hour)), `"cwd":"/w"`, `"cwd":"`+filepath.ToSlash(dir)+`"`)
		if !strings.Contains(text, filepath.ToSlash(dir)) {
			t.Fatal("premise: the transcript records no directory")
		}
		if err := os.WriteFile(filepath.Join(folder, name+".jsonl"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out := mined(t)
	for _, want := range []string{"4 transcripts: 4 read", "2 transcripts of other projects were not read"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
}
