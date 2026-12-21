package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/digest"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/verify"
	"github.com/altrace-dev-role/rashomon/test/perf/payload"
)

// TestInferredGate_AReadHandedInIsNotMadeAgain: the gate built from a read of
// the project's manifests that the caller hands in (manifestRead) reads no
// file where the read was made at the same root. Shown by removing the
// manifest after the first build: the second build, handed the read, still
// has the command. Controls: a build handed no read reads the files again and
// finds none, so the removal is seen; a read made at another root is not
// used; a spec's test gate still wins over a read handed in; and the index
// marks the gate it is given with learned, not the one built before it.
// Break: read the files again whatever is handed in, or use a read whatever
// its root.
func TestInferredGate_AReadHandedInIsNotMadeAgain(t *testing.T) {
	root := t.TempDir()
	manifest := filepath.Join(root, "go.mod")
	if err := os.WriteFile(manifest, []byte("module m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := []string{"go", "test", "./..."}
	var read manifestRead
	first := inferredGateFrom(root, nil, nil, &read)
	if first == nil || !slices.Equal(first.Argv, want) {
		t.Fatalf("the first build: %+v, want %v", first, want)
	}
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	if g := inferredGateFrom(root, nil, nil, nil); g != nil {
		t.Fatalf("premise: with the manifest removed a build handed no read has %+v, want none", g)
	}
	tested := &verify.ProjectIndex{ProjectKey: root, Entries: []verify.IndexEntry{{Family: "r@l", Kind: "test", Sessions: 1}}}
	second := inferredGateFrom(root, nil, tested, &read)
	if second == nil || !slices.Equal(second.Argv, want) {
		t.Fatalf("the build handed the read: %+v, want %v from the read, no file read again", second, want)
	}
	if !second.Learned || first.Learned {
		t.Errorf("learned: the first %v, the second %v; want the index's word on the gate it was given alone", first.Learned, second.Learned)
	}
	yes := true
	declares := &spec.Compiled{Sources: []spec.Source{{Path: filepath.Join(root, ".claude", "rashomon", "spec.json"), Trust: spec.Untrusted}}, Trust: spec.Untrusted,
		Gates: []spec.Declared{{ID: "spec:g", Gate: spec.Gate{ID: "g", Kind: "test", Argv: []string{"make"}, Match: "prefix", Required: &yes}}}}
	if g := inferredGateFrom(root, declares, nil, &read); g != nil {
		t.Errorf("a spec's test gate beside a read handed in: %+v, want none (a spec wins)", g)
	}
	if g := inferredGateFrom(t.TempDir(), nil, nil, &read); g != nil {
		t.Errorf("a read made at another root: %+v, want none, the other root's own files read", g)
	}
}

// TestInferredGate_TheStopViewJudgesTheReadThePromptMade: the name a prompt's
// note gives the inferred gate (inferredName) leaves the read it made with the
// caller, and the Stop view of the same call builds its gate from that read,
// so one call reads the project's manifests once. Shown as above, by removing
// the manifest between the two: the view handed the read still judges go
// test. Control: the view handed none reads the files, and has no inferred
// gate. Break: have the name keep its read to itself, or the view read again.
func TestInferredGate_TheStopViewJudgesTheReadThePromptMade(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "managed-settings.json"))
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(project, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(project, "go.mod")
	if err := os.WriteFile(manifest, []byte("module m\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if _, err := payload.WriteSession(root, 100, payload.Prompts); err != nil {
		t.Fatal(err)
	}
	st, err := store.OpenExisting(root)
	if err != nil {
		t.Fatal(err)
	}
	run, err := digest.ReadRun(st, payload.Session)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	d, err := digest.BuildFrom(run, st, payload.Session, "", payload.FinalMessage, now)
	if err != nil {
		t.Fatal(err)
	}
	p := recapPayload{SessionID: payload.Session, LastAssistantMessage: payload.FinalMessage,
		Harness: harnessSignal{HookEventName: "UserPromptSubmit"}, OK: true, CWD: project}

	var read manifestRead
	if name := inferredName(baseline.Key(project), nil, st.Key(), &read); name != "go test" {
		t.Fatalf("the note's name %q, want go test", name)
	}
	if err := os.Remove(manifest); err != nil {
		t.Fatal(err)
	}
	judged := func(read *manifestRead) string {
		t.Helper()
		turn, err := stopView(st, run, d, p, true, now, read)
		if err != nil {
			t.Fatal(err)
		}
		return turn.view.Programs[verify.InferredGateID]
	}
	if got := judged(nil); got != "" {
		t.Fatalf("premise: with the manifest removed the view handed no read judges %q, want no inferred gate", got)
	}
	if got := judged(&read); got != "go test" {
		t.Errorf("the view handed the prompt's read judges %q, want go test from the read, no file read again", got)
	}
}
