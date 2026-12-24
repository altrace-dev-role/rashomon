//go:build unix

package spend

import (
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
)

// TestW8A4_OnlyARegularFileIsASubagentTranscript: under subagents/ a named
// pipe called agent-*.jsonl was listed as a transcript, and the read of it
// waited on a writer that never came. Only a regular file is listed, a link
// to one is followed as a project folder's is, and a link that leads nowhere
// is listed as unreadable, not passed over. Break: list every entry of the
// name, and the pipe is back among the transcripts.
func TestW8A4_OnlyARegularFileIsASubagentTranscript(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "subagents")
	if err := os.MkdirAll(filepath.Join(sub, "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	real, deep := filepath.Join(sub, "agent-real.jsonl"), filepath.Join(sub, "deep", "agent-deep.jsonl")
	for _, p := range []string{real, deep, filepath.Join(dir, "elsewhere.jsonl")} {
		if err := os.WriteFile(p, []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := syscall.Mkfifo(filepath.Join(sub, "agent-pipe.jsonl"), 0o600); err != nil {
		t.Fatalf("mkfifo: %v", err)
	}
	linked, dangling := filepath.Join(sub, "agent-linked.jsonl"), filepath.Join(sub, "agent-dangling.jsonl")
	if err := os.Symlink(filepath.Join(dir, "elsewhere.jsonl"), linked); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "nowhere.jsonl"), dangling); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(sub, "agent-pipe.jsonl"), filepath.Join(sub, "agent-to-pipe.jsonl")); err != nil {
		t.Fatal(err)
	}

	out, unreadable := subagentFiles(sub)
	slices.Sort(out)
	want := []string{linked, real, deep}
	slices.Sort(want)
	if !slices.Equal(out, want) {
		t.Errorf("subagent transcripts = %v; want the regular files and the link to one, %v", out, want)
	}
	if !slices.Equal(unreadable, []string{dangling}) {
		t.Errorf("unreadable = %v; want the link that leads nowhere, %v", unreadable, dangling)
	}
}
