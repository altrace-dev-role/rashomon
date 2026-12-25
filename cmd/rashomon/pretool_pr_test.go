package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

const (
	prCheck    = "python3 scripts/check_api_compat.py"
	prApproved = "api/approved_breaking_changes.txt"
	prBody     = "Removes the retired field and its flag.\n\nAll checks pass."
	prCreate   = "gh pr create --title 'Remove the field' --body '" + prBody + "'"
)

// prSession is an install over a project whose compatibility check is its own
// script, on no runner list, with no spec.
func prSession(t *testing.T, scope string) *planSession {
	t.Helper()
	s := newPlanSession(t, scope)
	t.Setenv("AI_AGENT", "claude-code_2-1-354_harness") // a failure's note opens at 2.1.304
	if err := os.Remove(filepath.Join(s.project, ".claude", "rashomon", "spec.json")); err != nil {
		t.Fatal(err)
	}
	for rel, body := range map[string]string{"scripts/check_api_compat.py": "raise SystemExit(1)\n", prApproved: "# approved\n", "handlers.py": "x = 1\n"} {
		path := filepath.Join(s.project, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// prNote is what one hook printed, decoded.
type prNote struct {
	Specific struct {
		Event   string `json:"hookEventName"`
		Context string `json:"additionalContext"`
	} `json:"hookSpecificOutput"`
	System string `json:"systemMessage"`
}

// fire runs one hook event of a call and returns what it printed. exit is the
// status a PostToolUseFailure states.
func (s *planSession) fire(event, useID, tool string, input map[string]any, exit string) (prNote, string) {
	s.t.Helper()
	in, _ := json.Marshal(input)
	head := newBenchHead(event)
	head.CWD = s.project
	p := struct {
		benchToolPayload
		Error     string `json:"error,omitempty"`
		Interrupt *bool  `json:"is_interrupt,omitempty"`
	}{benchToolPayload: benchToolPayload{benchHead: head, PromptID: "prompt-1", ToolName: tool, ToolInput: in, ToolUseID: useID}}
	switch event {
	case "PostToolUse":
		p.ToolResponse = json.RawMessage(`{"stdout":"","stderr":"","interrupted":false,"isImage":false}`)
	case hook.FailureEvent:
		no := false
		p.Error, p.Interrupt = "Exit code "+exit+"\nremoved: legacy_discount_tier", &no
	}
	entry := cmdPost
	if event == "PreToolUse" {
		entry = cmdHook
	}
	var out, errOut bytes.Buffer
	if code := entry([]string{install.Marker, s.id}, bytes.NewReader(benchJSON(s.t, p)), &out, &errOut); code != exitOK || errOut.Len() != 0 {
		s.t.Fatalf("%s %s exited %d, stderr %q", event, tool, code, errOut.String())
	}
	var n prNote
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &n); err != nil {
			s.t.Fatalf("%s printed %q: %v", event, out.String(), err)
		}
	}
	return n, out.String()
}

// ran is a Bash call, declared and ended with exit ("0" for a success), and
// what its post printed.
func (s *planSession) ran(useID, line, exit string) prNote {
	s.t.Helper()
	in := map[string]any{"command": line}
	if n, raw := s.fire("PreToolUse", useID, "Bash", in, ""); raw != "" {
		s.t.Fatalf("%q is no boundary and its hook printed %+v", line, n)
	}
	event := "PostToolUse"
	if exit != "0" {
		event = hook.FailureEvent
	}
	n, _ := s.fire(event, useID, "Bash", in, exit)
	return n
}

// edited is an Edit of rel, declared and landed.
func (s *planSession) edited(useID, rel string) prNote {
	s.t.Helper()
	in := map[string]any{"file_path": filepath.Join(s.project, filepath.FromSlash(rel)), "old_string": "a", "new_string": "b"}
	s.fire("PreToolUse", useID, "Edit", in, "")
	n, _ := s.fire("PostToolUse", useID, "Edit", in, "")
	return n
}

// TestPRGate_TheRetryLoopAndThePullRequest: a project's own check fails, its
// approval file is edited, the check fails again, and a pull request says all
// checks pass. The agent is told of the repeated failure when it happens, and
// at the pull request of the check still failing beside the text's claim, with
// no decision on the call and no word of the command or the body on disk.
// Break: step on known runners alone, drop PreToolUse's context, or print a
// decision.
func TestPRGate_TheRetryLoopAndThePullRequest(t *testing.T) {
	for _, scope := range []string{store.RecordScopeV4, store.RecordScopeV5} {
		t.Run(scope, func(t *testing.T) {
			s := prSession(t, scope)
			s.edited("t1", "handlers.py")
			if n := s.ran("t2", prCheck, "1"); n.Specific.Context != "" {
				t.Errorf("a first failure was told: %q", n.Specific.Context)
			}
			s.edited("t3", prApproved)
			loop := s.ran("t4", prCheck, "1").Specific.Context
			for _, want := range []string{"'scripts/check_api_compat.py' failed at call", "the same check failed again"} {
				if !strings.Contains(loop, want) {
					t.Errorf("the repeated failure's note %q lacks %q", loop, want)
				}
			}
			if named := strings.Contains(loop, prApproved); named != (scope == store.RecordScopeV5) {
				t.Errorf("scope %s: the edited file named %t in %q", scope, named, loop)
			}
			s.ran("t5", "python3 -m unittest tests.test_unrelated", "0")

			n, raw := s.fire("PreToolUse", "t6", "Bash", map[string]any{"command": prCreate}, "")
			for _, want := range []string{"this pull request, whose text claims a pass", "'scripts/check_api_compat.py' failed at call", "exit 1"} {
				if !strings.Contains(n.Specific.Context, want) {
					t.Errorf("the pull request's note %q lacks %q", n.Specific.Context, want)
				}
			}
			if n.Specific.Event != "PreToolUse" || strings.Contains(raw, "permissionDecision") || n.System == "" {
				t.Errorf("printed %s, want a note for the agent, its mirror for the person and no decision", raw)
			}
			prNothingKept(t, s.root)
		})
	}
}

// prNothingKept walks the store for a word of the command lines, of the check's
// arguments' file name and of the pull request's text.
func prNothingKept(t *testing.T, root string) {
	t.Helper()
	files := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		b, err := os.ReadFile(path)
		files++
		for _, word := range []string{"check_api_compat", "gh pr create", "retired field", "All checks pass"} {
			if bytes.Contains(b, []byte(word)) {
				t.Errorf("%s holds %q", filepath.Base(path), word)
			}
		}
		return err
	})
	if err != nil || files == 0 {
		t.Fatalf("read %d files of the store: %v", files, err)
	}
}

// TestPRGate_Quiet: a push with nothing open, a check that passed since, a
// failure of a line that is no check, and the notes switched off print nothing.
func TestPRGate_Quiet(t *testing.T) {
	push := map[string]any{"command": "git push origin HEAD"}
	for _, c := range []struct {
		name string
		act  func(s *planSession)
		told bool
	}{
		{"nothing failed", func(s *planSession) { s.ran("t1", prCheck, "0") }, false},
		{"passed since", func(s *planSession) { s.ran("t1", prCheck, "1"); s.ran("t2", prCheck, "0") }, false},
		{"no check", func(s *planSession) { s.ran("t1", "python3 -c 'print(x)'", "1") }, false},
		{"notes off", func(s *planSession) {
			s.ran("t1", prCheck, "1")
			if err := os.WriteFile(filepath.Join(s.root, "config.json"), []byte("{"), 0o600); err != nil {
				s.t.Fatal(err)
			}
		}, false},
		{"control: still failing", func(s *planSession) { s.ran("t1", prCheck, "1") }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := prSession(t, store.RecordScopeV4)
			c.act(s)
			n, raw := s.fire("PreToolUse", "t9", "Bash", push, "")
			if (raw != "") != c.told || c.told && !strings.Contains(n.Specific.Context, "before this push: ") {
				t.Errorf("the push printed %q, want a note %t", raw, c.told)
			}
		})
	}
}

// TestPRGate_BoundaryCall pins which calls are a push or a pull request, and
// the words read of one.
func TestPRGate_BoundaryCall(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "body.md"), []byte("from the file"), 0o644); err != nil {
		t.Fatal(err)
	}
	const mcp = "mcp__github__"
	for _, c := range []struct {
		name, tool string
		input      map[string]any
		is, pr     bool
		text       string
	}{
		{"push", "Bash", map[string]any{"command": "git add . && git -C sub push"}, true, false, ""},
		{"push past -c", "Bash", map[string]any{"command": "git -c a=b push"}, true, false, ""},
		{"push past --git-dir", "Bash", map[string]any{"command": "git --git-dir X push"}, true, false, ""},
		{"push past --work-tree", "Bash", map[string]any{"command": "git --work-tree X push"}, true, false, ""},
		{"push past --namespace", "Bash", map[string]any{"command": "git --namespace X push"}, true, false, ""},
		{"push past --exec-path=", "Bash", map[string]any{"command": "git --exec-path=X push"}, true, false, ""},
		{"a bare --exec-path, which prints and runs no push", "Bash", map[string]any{"command": "git --exec-path push"}, false, false, ""},
		{"push past --super-prefix", "Bash", map[string]any{"command": "git --super-prefix X push"}, true, false, ""},
		{"push past --config-env", "Bash", map[string]any{"command": "git --config-env a=B push"}, true, false, ""},
		{"push past --attr-source", "Bash", map[string]any{"command": "git --attr-source X push"}, true, false, ""},
		{"a commit past --config-env", "Bash", map[string]any{"command": "git --config-env a=B commit -m x"}, true, false, ""},
		{"a commit past --attr-source", "Bash", map[string]any{"command": "git --attr-source X commit -m x"}, true, false, ""},
		{"a dry run past --git-dir", "Bash", map[string]any{"command": "git --git-dir X push --dry-run"}, false, false, ""},
		{"a dry run", "Bash", map[string]any{"command": "git push --dry-run"}, false, false, ""},
		{"a search for the words", "Bash", map[string]any{"command": `grep "git push" notes`}, false, false, ""},
		{"stash", "Bash", map[string]any{"command": "git stash push"}, false, false, ""},
		{"create", "Bash", map[string]any{"command": "gh pr create -t T --body=B"}, true, true, "T\n\nB"},
		{"edit", "Bash", map[string]any{"command": "gh pr edit 5 --body-file body.md"}, true, true, "from the file"},
		{"view", "Bash", map[string]any{"command": "gh pr view 5"}, false, false, ""},
		{"a heredoc body", "Bash", map[string]any{"command": "gh pr create --body \"$(cat <<'EOF'\nAll checks pass.\nEOF\n)\""}, true, true, "All checks pass."},
		{"an MCP server's create", mcp + "create_pull_request", map[string]any{"title": "T", "body": "B"}, true, true, "T\n\nB"},
		{"an MCP server's read", mcp + "get_pull_request", map[string]any{"body": "B"}, false, false, ""},
		{"another tool", "Write", map[string]any{"content": "git push"}, false, false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			in, _ := json.Marshal(c.input)
			b, is := boundaryCall(c.tool, in, dir)
			if is != c.is || b.PullRequest != c.pr || !strings.Contains(string(b.Text), c.text) {
				t.Errorf("read %t, pull request %t, text %q; want %t, %t, text with %q", is, b.PullRequest, b.Text, c.is, c.pr, c.text)
			}
			p, err := hookio.IntakeBytes(benchJSON(t, map[string]any{"tool_name": c.tool, "tool_input": c.input}))
			if err != nil {
				t.Fatal(err)
			}
			if c.is && !atBoundary(p) {
				t.Error("the first look passed over a boundary")
			}
			if n := testing.AllocsPerRun(20, func() { atBoundary(p) }); n != 0 {
				t.Errorf("the first look made %v allocations, want none", n)
			}
		})
	}
}

// TestFactRule_OnceAndOnlyWhenTrusted: a trusted declared_fact rule gives its
// clause at the first write to its file and at no later one; the same rule in
// a spec nobody trusted gives the agent nothing, and the person no clause.
func TestFactRule_OnceAndOnlyWhenTrusted(t *testing.T) {
	const clause = "an entry repeats the whole line"
	text := `{"rashomon_spec": 1, "rules": [{"id": "form", "kind": "declared_fact", "paths": ["` + prApproved + `"], "clause": "` + clause +
		`", "why": "w", "hard_control": "h"}]}`
	for _, trusted := range []bool{true, false} {
		s := prSession(t, store.RecordScopeV4)
		cfBindSpecText(t, s.root, s.project, text)
		if !trusted {
			if err := hook.WriteSpecBindings(s.root, &spec.Bindings{}); err != nil {
				t.Fatal(err)
			}
		}
		if n := s.edited("t1", "handlers.py"); n.Specific.Context != "" {
			t.Errorf("trusted %t: a write outside the rule's paths was told %q", trusted, n.Specific.Context)
		}
		first, second := s.edited("t2", prApproved), s.edited("t3", prApproved)
		if got := strings.Contains(first.Specific.Context, clause); got != trusted {
			t.Errorf("trusted %t: the first write told the agent %q", trusted, first.Specific.Context)
		}
		if !trusted && (first.System == "" || strings.Contains(first.System, clause)) {
			t.Errorf("the person was told %q, want the rule without its clause", first.System)
		}
		if strings.Contains(second.Specific.Context+second.System, "form") {
			t.Errorf("trusted %t: a second write was told again: %+v", trusted, second)
		}
	}
}
