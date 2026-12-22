package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/test/perf/payload"
)

// TestStandsFirstFilesItsNoteAndSaysSo holds standsFirst's own filing of the
// turn's no-spec note. A typed first request that names nothing, in a project
// with nothing to give, is turned away by standsFirst, which files the note
// itself and marks the payload (specNoted), so the catch-up's noteTurnSpec
// makes no second discovery. The end-to-end test of the note holds it from the
// outside; nothing held the mark, because a second filing writes the same note
// and no printed output differs. Break: file no note, or file it and leave the
// mark off.
func TestStandsFirstFilesItsNoteAndSaysSo(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "managed-settings.json"))
	root, _ := benchStarted(t)
	st, err := store.OpenExisting(root)
	if err != nil {
		t.Fatal(err)
	}
	// The note is a file in the session's run directory, which SessionStart
	// makes in a real session; a write into a missing directory is a missed
	// note, and this test would read that as standsFirst's fault.
	if err := os.MkdirAll(st.RunDir(benchSessionID), 0o700); err != nil {
		t.Fatal(err)
	}
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pp := pendingPayload{recapPayload: recapPayload{SessionID: benchSessionID, CWD: project}, PromptID: payload.PromptID(0),
		Prompt: []byte("Now add a test for a key that is too long.")}
	if standsFirst(st, &store.Run{}, &pp, promptProject{}, func() *spec.Compiled { return nil }) {
		t.Error("a request that names nothing, in a project with nothing to give, stands first")
	}
	projectDir, managedDir := specDirs()
	if !hook.SpecNoted(st, benchSessionID, payload.PromptID(0), project, projectDir, managedDir) {
		t.Error("standsFirst filed no no-spec note")
	}
	if !pp.specNoted {
		t.Error("standsFirst filed the note and did not mark the payload, so noteTurnSpec discovers a second time")
	}
}
