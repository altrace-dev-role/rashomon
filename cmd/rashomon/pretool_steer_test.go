package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/harness"
	"github.com/altrace-dev-role/rashomon/internal/hookio"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// sgPayload is a PreToolUse payload of tool over input, as the hook reads one.
func sgPayload(t *testing.T, tool, input string) *hookio.Payload {
	t.Helper()
	p, err := hookio.IntakeBytes([]byte(`{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/tmp","tool_use_id":"t","tool_name":"` +
		tool + `","tool_input":` + input + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestSG1e_AnyOtherCallCostsOneScan: a call that is not Bash, or whose input
// holds neither gh nor git, is turned away with no allocation and before the
// handler or the store is touched (both are nil here, so a step past the guard
// would panic, and the recovered panic would allocate). Break: decode the
// input before the scan.
func TestSG1e_AnyOtherCallCostsOneScan(t *testing.T) {
	for _, c := range []struct {
		tool, input string
		want        bool
	}{
		{"Bash", `{"command":"go test ./..."}`, false},
		{"Bash", `{"command":"ls"}`, false},
		{"Edit", `{"file_path":"/tmp/git.go","old_string":"gh","new_string":"git push"}`, false},
		{"BashOutput", `{"command":"git push"}`, false},
		{"Bash", `{"command":"git push"}`, true},
		{"Bash", `{"command":"gh pr create"}`, true},
	} {
		p := sgPayload(t, c.tool, c.input)
		if got := mayHandOff(p); got != c.want {
			t.Errorf("mayHandOff(%s %s) = %t, want %t", c.tool, c.input, got, c.want)
		}
		if n := testing.AllocsPerRun(100, func() { mayHandOff(p) }); n != 0 {
			t.Errorf("mayHandOff(%s %s) allocates %v times, want 0", c.tool, c.input, n)
		}
		if c.want {
			continue
		}
		var out bytes.Buffer
		if n := testing.AllocsPerRun(100, func() { _ = preToolSteer(&out, p, nil, nil, harness.Identity{}, nil) }); n != 0 || out.Len() != 0 {
			t.Errorf("preToolSteer(%s %s) allocates %v times and printed %q, want neither", c.tool, c.input, n, out.String())
		}
	}
	if mayHandOff(nil) {
		t.Error("mayHandOff of no payload = true")
	}
}

// TestSG1f_TheKindIsTheCommandsOwn: a push and a pull request command are read
// where they run, past the program's own options; a draft, a dry run, another
// subcommand and the same words inside another command's argument are neither.
// Break: search the line for the words.
func TestSG1f_TheKindIsTheCommandsOwn(t *testing.T) {
	for _, c := range []struct {
		line string
		want steer.Kind
	}{
		{"git push", kindPush},
		{"git push -u origin HEAD", kindPush},
		{"git -C sub push", kindPush},
		{"git -c user.name=push push --force-with-lease", kindPush},
		{"/usr/bin/git push", kindPush},
		{"git add -A && git commit -m wip && git push", kindPush},
		{"gh pr create --fill", kindPR},
		{`gh pr create --title t --body "ran git push --dry-run"`, kindPR},
		{"gh -R o/r pr create --fill", kindPR},
		{"gh pr create --fill && git push", kindPR},
		{"git push --dry-run", ""},
		{"git push -n origin", ""},
		{"gh pr create --draft --fill", ""},
		{"gh pr create -d", ""},
		{"gh pr view 3", ""},
		{"gh issue create --title 'gh pr create'", ""},
		{"git status", ""},
		{"git stash push", ""},
		{"git", ""},
		{`git commit -m "then git push"`, ""},
		{`echo "gh pr create"`, ""},
		{"", ""},
	} {
		if got := handoffKind(c.line); got != c.want {
			t.Errorf("handoffKind(%q) = %q, want %q", c.line, got, c.want)
		}
	}
}

// sgEnv is continueEnv on a client past PreToolUse's probed floor, with a
// script in the project.
func sgEnv(t *testing.T) *continueEnv {
	t.Helper()
	e := newContinueEnv(t)
	t.Setenv("AI_AGENT", "claude-code_2-1-354_harness")
	p := filepath.Join(e.cwd, "scripts", "check.sh")
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("exit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return e
}

// before fires the PreToolUse of a Bash line and returns what it printed.
func (e *continueEnv) before(prompt, id, line string) string {
	e.t.Helper()
	in, err := json.Marshal(map[string]string{"command": line})
	if err != nil {
		e.t.Fatal(err)
	}
	p := benchToolPayload{benchHead: benchHead{e.session, benchTranscript, e.cwd, "default", "PreToolUse"},
		PromptID: prompt, ToolName: "Bash", ToolInput: in, ToolUseID: id}
	var out, stderr bytes.Buffer
	if code := cmdHook([]string{install.Marker, e.installID}, bytes.NewReader(benchJSON(e.t, p)), &out, &stderr); code != exitOK || stderr.Len() != 0 {
		e.t.Fatalf("hook %s: exit %d, stderr %q", id, code, stderr.String())
	}
	return out.String()
}

// context is the additionalContext of what a PreToolUse printed, "" where it
// printed nothing. Anything else beside it that could decide the call fails.
func (e *continueEnv) context(printed string) string {
	e.t.Helper()
	if printed == "" {
		return ""
	}
	var o struct {
		Decision           any            `json:"decision"`
		Continue           any            `json:"continue"`
		HookSpecificOutput map[string]any `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(printed), &o); err != nil {
		e.t.Fatalf("PreToolUse printed %q: %v", printed, err)
	}
	if _, decides := o.HookSpecificOutput["permissionDecision"]; decides || o.Decision != nil || o.Continue != nil {
		e.t.Errorf("PreToolUse printed a decision: %s", printed)
	}
	s, _ := o.HookSpecificOutput["additionalContext"].(string)
	return s
}

// TestSG1g_APushOverAFailureIsToldOnce: before a push or a pull request
// command, a line that failed with no pass since is said, by its script where
// it has one and its program where it has none, as context and never a
// decision; the same push again under the prompt is silent, and so is one
// after the line passed. Break: print a decision, or read a recovered line.
func TestSG1g_APushOverAFailureIsToldOnce(t *testing.T) {
	const tail = " failed 1 times in this session with no passing run recorded."
	for _, c := range []struct{ name, failed, handoff, want string }{
		{"push, a script", "./scripts/check.sh", "git push origin HEAD", "rashomon record: before this push command, 'scripts/check.sh'" + tail},
		{"push, a program", "checkapi --strict", "git push origin HEAD", "rashomon record: before this push command, 'checkapi'" + tail},
		{"pull request, a script", "./scripts/check.sh", "gh pr create --fill", "rashomon record: before this pull request command, 'scripts/check.sh'" + tail},
		{"pull request, a program", "checkapi --strict", "gh pr create --fill", "rashomon record: before this pull request command, 'checkapi'" + tail},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := sgEnv(t)
			line := map[string]any{"command": c.failed}
			e.tool("p1", "t1", "Bash", line, 1)
			if got := e.context(e.before("p1", "t2", c.handoff)); got != c.want {
				t.Errorf("the note says %q, want %q", got, c.want)
			}
			if got := e.before("p1", "t3", c.handoff); got != "" {
				t.Errorf("the second one under the prompt printed %q", got)
			}
			e.tool("p2", "t4", "Bash", line, 0)
			if got := e.before("p2", "t5", c.handoff); got != "" {
				t.Errorf("after the line passed it printed %q", got)
			}
		})
	}
}

// TestSG1h_AGateNotGreenIsToldBeforeAPush: with no failed line, a trusted
// spec's required gate with an edit after its last pass is said by its id;
// after a pass it is not. Break: drop the gate half.
func TestSG1h_AGateNotGreenIsToldBeforeAPush(t *testing.T) {
	e := sgEnv(t)
	cfBindSpecText(t, e.root, baseline.Key(e.cwd), rh7cOneGate)
	e.goTest("p1", "t1", 0)
	if got := e.before("p1", "t2", "git push"); got != "" {
		t.Errorf("a push over a green gate printed %q", got)
	}
	if err := os.WriteFile(filepath.Join(e.cwd, "a.go"), []byte("package m\n\nvar b = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.edit("p1", "t3")
	const want = "rashomon record: before this push command, gate 'unit' is failing or unverified after the last edit."
	if got := e.context(e.before("p1", "t4", "git push")); got != want {
		t.Errorf("the note says %q, want %q", got, want)
	}
}

// TestSG1i_WhereNoNoteMayGoNothingIsPrinted: a client below the probed floor,
// a person who gave no consent, a draft and a dry run print nothing over an
// open failure. Break: print whatever Route held back.
func TestSG1i_WhereNoNoteMayGoNothingIsPrinted(t *testing.T) {
	for _, c := range []struct {
		name, handoff string
		set           func(t *testing.T, e *continueEnv)
	}{
		{"below the floor", "git push", func(t *testing.T, _ *continueEnv) { t.Setenv("AI_AGENT", "claude-code_2-1-353_harness") }},
		{"no consent", "git push", func(t *testing.T, e *continueEnv) {
			if err := store.WriteSteerDisclosureMarker(e.root, 0); err != nil {
				t.Fatal(err)
			}
		}},
		{"a draft", "gh pr create --draft", func(*testing.T, *continueEnv) {}},
		{"a dry run", "git push --dry-run", func(*testing.T, *continueEnv) {}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := sgEnv(t)
			e.tool("p1", "t1", "Bash", map[string]any{"command": "./scripts/check.sh"}, 1)
			c.set(t, e)
			if got := e.before("p1", "t2", c.handoff); got != "" {
				t.Errorf("printed %q, want nothing", got)
			}
		})
	}
}
