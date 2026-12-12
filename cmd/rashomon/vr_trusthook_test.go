package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

// TestVR_T36_HookBuiltIndexLessonNeedsTrust (FAILS today, derived): the
// repository's committed graph file declares a lesson, the built index is not
// committed, and the session-start hook builds it (graph sync -hook). The
// person has not trusted the file, so the lesson is not sent and the person
// sees one line saying how to trust it: the predicates are T37's.
//
// This file is apart from vr_trust_test.go because the hook's own
// preconditions (a store, consent that covers the build, an unpaused store, a
// git root) are arranged here by the row and not read from a run before: the
// arrangement asserts that the hook built the index, so a red row is the
// product's and not a hook that did nothing.
func TestVR_T36_HookBuiltIndexLessonNeedsTrust(t *testing.T) {
	e := newLessonEnv(t)
	root := e.cwd
	graphProject(t, root)
	idx := filepath.Join(root, filepath.FromSlash(graph.GraphFile))
	if err := os.Remove(idx); err != nil {
		t.Fatalf("arrangement: the committed-index fixture left no index to remove: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte(strings.Repeat("a", 40)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	in := benchJSON(t, benchHead{"s0", benchTranscript, root, "default", "SessionStart"})
	if code := cmdGraphSync(bytes.NewReader(in)); code != exitOK {
		t.Fatalf("graph sync -hook: exit %d", code)
	}
	if _, err := os.Stat(idx); err != nil {
		t.Fatalf("arrangement: the sync hook did not build the index at %s (consent, store or git root not arranged): %v", idx, err)
	}
	e.cwd = filepath.Join(root, "services", "auth")
	e.start("s1")
	out := e.prompt("s1", "p1", vrDeclaredPrompt)
	t.Logf("model-facing note (additionalContext):\n%s", out.context)
	t.Logf("person-facing message (systemMessage):\n%s", out.system)
	vrUntrustedHolds(t, out)
}
