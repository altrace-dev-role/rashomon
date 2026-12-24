package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/test/perf/payload"
)

// TestRecapPrompt_TheTurnsSpecDiscoveryReadsThePromptsKey: the turn's no-spec
// discovery is made under the project key the prompt already read
// (pendingPayload.projectKey), with no second walk from the cwd, and a payload
// that carries none walks as before. The project holds a spec, so a discovery
// under its own key finds one and notes nothing; one under a key that is no
// repository has no root to walk to and notes the turn as having none, which
// only a discovery that read the key it was handed can do.
func TestRecapPrompt_TheTurnsSpecDiscoveryReadsThePromptsKey(t *testing.T) {
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	t.Setenv("RASHOMON_MANAGED_SETTINGS_PATH", filepath.Join(t.TempDir(), "managed-settings.json"))
	root, _ := benchStarted(t)
	st, err := store.OpenExisting(root)
	if err != nil {
		t.Fatal(err)
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project, elsewhere := filepath.Join(base, "project"), filepath.Join(base, "elsewhere")
	cwd := filepath.Join(project, "pkg")
	for _, d := range []string{filepath.Join(project, ".git"), cwd, elsewhere} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	specFile := filepath.Join(project, ".claude", "rashomon", "spec.json")
	if err := os.MkdirAll(filepath.Dir(specFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(specFile, []byte(specNoteSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := baseline.Key(cwd); got != project {
		t.Fatalf("premise: baseline.Key(%q) = %q, want %q", cwd, got, project)
	}
	projectDir, managedDir := specDirs()
	run := &store.Run{}
	for _, c := range []struct {
		name, key string
		noted     bool
	}{
		{"no key on the payload walks from the cwd", "", false},
		{"the prompt's key", project, false},
		{"a key that is no repository", elsewhere, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			st.ClearNoSpec(benchSessionID)
			pp := pendingPayload{recapPayload: recapPayload{SessionID: benchSessionID, CWD: cwd},
				PromptID: payload.PromptID(0), projectKey: c.key}
			noteTurnSpec(st, run, &pp)
			if !pp.specNoted {
				t.Fatal("noteTurnSpec made no discovery")
			}
			if got := hook.SpecNoted(st, benchSessionID, pp.PromptID, cwd, projectDir, managedDir); got != c.noted {
				t.Errorf("the turn noted as having no spec = %v, want %v", got, c.noted)
			}
			want := preflightSpec(st, run, cwd, projectDir, managedDir)
			if got := preflightSpecAt(st, run, cwd, baseline.Key(cwd), projectDir, managedDir); (got == nil) != (want == nil) {
				t.Errorf("preflightSpecAt under the cwd's key found a spec = %v; preflightSpec = %v", got != nil, want != nil)
			}
		})
	}
}
