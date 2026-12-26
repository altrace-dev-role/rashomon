package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-ai/rashomon/internal/baseline"
	"github.com/altrace-ai/rashomon/internal/install"
	"github.com/altrace-ai/rashomon/internal/steer"
	"github.com/altrace-ai/rashomon/internal/steer/render/slot"
	"github.com/altrace-ai/rashomon/internal/store"
)

// The Stop's continue, through recapTurnWith: the router's three functions are
// stood in for to isolate recapTurnWith from client-version floors while
// everything else is the binary's own.

// continueEnv is a started machine whose project has a go.mod and a CI file
// that runs go test, so the Stop judges a test command the project names.
type continueEnv struct {
	*lessonEnv
	session string
	routed  []steer.Context
	found   []steer.Finding
	// answer is what the stand-in router gives; nil continues the turn with
	// the finding's own text.
	answer *steer.Output
	shut   bool
}

func newContinueEnv(t *testing.T) *continueEnv {
	t.Helper()
	e := &continueEnv{lessonEnv: newLessonEnv(t), session: "sess-continue"}
	t.Setenv("AI_AGENT", "claude-code_2-1-340_harness")
	for name, body := range map[string]string{
		"go.mod":                   "module m\n",
		".github/workflows/ci.yml": "on: push\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n",
		"a.go":                     "package m\n",
		".git/HEAD":                "ref: refs/heads/main\n",
	} {
		p := filepath.Join(e.cwd, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e.start(e.session)
	return e
}

// tool records one finished call of the turn.
func (e *continueEnv) tool(prompt, id, name string, input map[string]any, exit int) {
	e.t.Helper()
	in, err := json.Marshal(input)
	if err != nil {
		e.t.Fatal(err)
	}
	p := benchToolPayload{benchHead: benchHead{e.session, benchTranscript, e.cwd, "default", "PreToolUse"},
		PromptID: prompt, ToolName: name, ToolInput: in, ToolUseID: id}
	var stderr bytes.Buffer
	if code := hookOnly([]string{install.Marker, e.installID}, bytes.NewReader(benchJSON(e.t, p)), &stderr); code != exitOK {
		e.t.Fatalf("hook %s: exit %d, stderr %q", id, code, stderr.String())
	}
	p.HookEventName, p.ToolResponse = "PostToolUse", json.RawMessage(`{"stdout":"ok  \tm\t0.1s\n","stderr":"","interrupted":false}`)
	b := benchJSON(e.t, p)
	if exit != 0 {
		p.HookEventName, p.ToolResponse = "PostToolUseFailure", nil
		b = benchJSON(e.t, struct {
			benchToolPayload
			Error string `json:"error"`
		}{p, "Exit code 1\n--- FAIL: TestA (0.00s)\nFAIL\nFAIL\tm\t0.1s\nFAIL\n"})
	}
	if code := cmdPost([]string{install.Marker, e.installID}, bytes.NewReader(b), &bytes.Buffer{}, &stderr); code != exitOK {
		e.t.Fatalf("post %s: exit %d, stderr %q", id, code, stderr.String())
	}
}

func (e *continueEnv) edit(prompt, id string) {
	e.t.Helper()
	e.tool(prompt, id, "Edit", map[string]any{"file_path": filepath.Join(e.cwd, "a.go"), "old_string": "a", "new_string": "b"}, 0)
}

func (e *continueEnv) goTest(prompt, id string, exit int) {
	e.t.Helper()
	e.tool(prompt, id, "Bash", map[string]any{"command": "go test ./..."}, exit)
}

func (e *continueEnv) router() stopRouter {
	return stopRouter{
		allowed: func(event string, _ steer.Client) bool { return event == "Stop" && !e.shut },
		route: func(ctx *steer.Context, found []steer.Finding) steer.Output {
			e.routed, e.found = append(e.routed, *ctx), append(e.found, found...)
			if e.answer != nil {
				return *e.answer
			}
			return steer.Output{StopContinue: found[0].Message.Text(), SystemMessage: "told the agent"}
		},
		marshal: func(o steer.Output, event string, _ steer.Client) ([]byte, error) {
			return []byte("continue " + event + "|" + o.StopContinue + "|" + o.SystemMessage), nil
		},
	}
}

// stop fires the Stop of prompt with msg as the final message and returns
// what it printed.
func (e *continueEnv) stop(prompt, msg string, active bool) string {
	e.t.Helper()
	return e.stopMode(prompt, msg, active, "default")
}

func (e *continueEnv) stopMode(prompt, msg string, active bool, mode string) string {
	e.t.Helper()
	in := benchJSON(e.t, map[string]any{"session_id": e.session, "transcript_path": benchTranscript, "cwd": e.cwd,
		"permission_mode": mode, "hook_event_name": "Stop", "prompt_id": prompt, "stop_hook_active": active, "last_assistant_message": msg})
	var out, errb bytes.Buffer
	if err := recapTurnWith(e.router(), []string{install.Marker, e.installID}, bytes.NewReader(in), &out, &errb); err != nil {
		e.t.Fatalf("Stop: %v, stderr %q", err, errb.String())
	}
	return out.String()
}

const untestedText = "rashomon record: no 'go test' run is recorded after the last edit. " +
	"This turn was continued once so the run can happen before it ends."

// TestStopContinue_AnUntestedDoneClaimContinuesOnce: a done claim over an edit
// no test run followed prints the continue in place of the end line, at the
// first Stop alone; the second Stop, which the payload marks active, routes
// nothing and prints the end line over what the turn then did: verified, not
// run, or its failure. Break: route at an active Stop, or hold the second
// Stop's line as a replay of the first.
func TestStopContinue_AnUntestedDoneClaimContinuesOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		then func(e *continueEnv)
		want string
	}{
		{"then the test ran and passed", func(e *continueEnv) { e.goTest("p1", "t2", 0) }, "Confirmed: continued once, then go test (inferred) passed (call 5)."},
		{"then nothing ran", func(*continueEnv) {}, "not run after the last edit"},
		{"then the test failed", func(e *continueEnv) { e.goTest("p1", "t2", 1) }, "go test exited 1 after the last edit"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newContinueEnv(t)
			e.edit("p1", "t1")
			if got, want := e.stop("p1", "Done.", false), "continue Stop|"+untestedText+"|told the agent"; got != want {
				t.Fatalf("first Stop printed %q, want %q", got, want)
			}
			if ctx := e.routed[0]; !ctx.ContinueAtStop || ctx.StopHookActive || ctx.PromptID == nil || *ctx.PromptID != "p1" || ctx.Attendance != steer.AttendanceAttended {
				t.Errorf("routed under %+v, want the continue asked for on p1, attended", ctx)
			}
			c.then(e)
			second := e.stop("p1", "Done.", true)
			if len(e.routed) != 1 {
				t.Errorf("the second Stop routed: %d calls", len(e.routed))
			}
			if !strings.Contains(second, c.want) || strings.Contains(second, "continue Stop") {
				t.Errorf("second Stop printed %q, want an end line with %q", second, c.want)
			}
			if third := e.stop("p1", "Done.", true); third != "" {
				t.Errorf("a replay of the second Stop printed %q, want nothing", third)
			}
		})
	}
}

// TestStopContinue_AFailedTestContinues: a done claim over a failed run is
// told the run's exit.
func TestStopContinue_AFailedTestContinues(t *testing.T) {
	e := newContinueEnv(t)
	e.edit("p1", "t1")
	e.goTest("p1", "t2", 1)
	if got := e.stop("p1", "Done. All tests pass.", false); !strings.Contains(got, "|rashomon record: the last 'go test' run exited 1 and no later pass is recorded.") {
		t.Errorf("Stop printed %q, want the failed run named", got)
	}
}

// TestStopContinue_WhereItDoesNotContinueTheLineIsTodays: each case prints,
// byte for byte, the line a Stop prints with the channel shut, and routes
// nothing. Break: drop a guard, and the case's Stop is continued or its line
// changes.
func TestStopContinue_WhereItDoesNotContinueTheLineIsTodays(t *testing.T) {
	run := func(t *testing.T, msg string, set func(t *testing.T, e *continueEnv)) (string, int) {
		t.Helper()
		e := newContinueEnv(t)
		e.edit("p1", "t1")
		set(t, e)
		// The line names the project's folder, a new one for each case.
		return strings.ReplaceAll(e.stop("p1", msg, false), filepath.Base(e.cwd), "PROJECT"), len(e.routed)
	}
	config := func(body string) func(*testing.T, *continueEnv) {
		return func(t *testing.T, e *continueEnv) {
			t.Helper()
			if err := os.WriteFile(filepath.Join(e.root, store.FileConfig), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	shut := func(_ *testing.T, e *continueEnv) { e.shut = true }
	today, n := run(t, "Done.", shut)
	if n != 0 || !strings.Contains(today, "not run after the last edit") {
		t.Fatalf("premise: a shut channel routed %d and printed %q", n, today)
	}
	for _, c := range []struct {
		name string
		set  func(*testing.T, *continueEnv)
	}{
		{"continue_untested off", config(`{"continue_untested":false}`)},
		{"steer off", config(`{"steer_user":"off"}`)},
		{"config.json unreadable", config(`{`)},
		{"no agreement to notes", func(t *testing.T, e *continueEnv) {
			if err := os.Remove(filepath.Join(e.root, store.FileSteerDisclosure)); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, n := run(t, "Done.", c.set); n != 0 || got != today {
				t.Errorf("routed %d, printed %q; want 0 and today's line %q", n, got, today)
			}
		})
	}
	t.Run("the summary switch off", func(t *testing.T) {
		off := `{"summary":false}`
		want, _ := run(t, "Done.", func(t *testing.T, e *continueEnv) { config(off)(t, e); shut(t, e) })
		if got, n := run(t, "Done.", config(off)); n != 0 || got != want {
			t.Errorf("routed %d, printed %q; want 0 and %q", n, got, want)
		}
	})
	t.Run("no claim", func(t *testing.T) {
		const msg = "I changed a.go."
		want, _ := run(t, msg, shut)
		if got, n := run(t, msg, func(*testing.T, *continueEnv) {}); n != 0 || got != want {
			t.Errorf("routed %d, printed %q; want 0 and %q", n, got, want)
		}
	})
}

// TestStopContinue_WhatTheRouterHoldsBackLeavesTheLine: a full window and a
// session with no reader print the end line alone; a held-out session's
// notice follows it. Break: drop the end line wherever a continue was routed.
func TestStopContinue_WhatTheRouterHoldsBackLeavesTheLine(t *testing.T) {
	for _, c := range []struct {
		name, notice string
	}{{"the window is full", ""}, {"held out", "the holdout notice"}} {
		e := newContinueEnv(t)
		e.edit("p1", "t1")
		e.answer = &steer.Output{SystemMessage: c.notice}
		got := systemMessage(t, e.stop("p1", "Done.", false))
		if len(e.routed) != 1 || !strings.Contains(got, "not run after the last edit") || !strings.HasSuffix(got, c.notice) {
			t.Errorf("%s: routed %d, printed %q; want the end line, then %q", c.name, len(e.routed), got, c.notice)
		}
		if again := e.stop("p1", "Done.", true); again != "" {
			t.Errorf("%s: a Stop replayed with no continue before it printed %q, want nothing (H-101)", c.name, again)
		}
	}
}

// TestStopContinue_DontAskIsAPersonsSession: dontAsk says which tools run
// without a prompt, not that nobody is there, so the call is routed attended;
// under CI it is not. Break: read dontAsk as nobody there, and the continue of
// every session that has it on is kept back.
func TestStopContinue_DontAskIsAPersonsSession(t *testing.T) {
	e := newContinueEnv(t)
	e.edit("p1", "t1")
	e.answer = &steer.Output{}
	e.stopMode("p1", "Done.", false, "dontAsk")
	if len(e.routed) != 1 || e.routed[0].Attendance != steer.AttendanceAttended {
		t.Errorf("routed %+v, want one attended call", e.routed)
	}
	t.Setenv("CI", "true")
	e.edit("p2", "t2")
	e.stopMode("p2", "Done.", false, "dontAsk")
	if len(e.routed) != 2 || e.routed[1].Attendance != steer.AttendanceUnattended {
		t.Errorf("under CI routed %+v, want a second call, unattended", e.routed)
	}
}

// TestStopContinue_TheLiveRouterOpensAtTheProbedFloor: the production router's
// Stop channel is open at and above the P-TRU-1 probed floor (2.1.354) and
// shut below it.
func TestStopContinue_TheLiveRouterOpensAtTheProbedFloor(t *testing.T) {
	r := liveStopRouter()
	if r.route == nil || r.marshal == nil {
		t.Fatal("the live router is missing a function")
	}
	if !r.allowed("Stop", steer.Client{Version: "2.1.354", Source: steer.VersionSourceEnv, MirrorInBand: true}) {
		t.Error("the live router's Stop channel is shut at the probed floor 2.1.354")
	}
	if r.allowed("Stop", steer.Client{Version: "2.1.340", Source: steer.VersionSourceEnv, MirrorInBand: true}) {
		t.Error("the live router's Stop channel is open below the probed floor 2.1.354")
	}
}

// TestStopContinue_TheAsideNamesABinaryThePersonHas: the settings install's
// person has rashomon by name; the plugin's binary is on no PATH, so it is
// named by its path, and by name where that path cannot be printed.
func TestStopContinue_TheAsideNamesABinaryThePersonHas(t *testing.T) {
	old := executablePath
	t.Cleanup(func() { executablePath = old })
	for _, c := range []struct {
		name   string
		plugin bool
		path   string
		err    error
		want   slot.Self
	}{
		{"settings install", false, "/opt/p/rashomon", nil, slot.SelfName},
		{"plugin", true, "/opt/p/rashomon", nil, "/opt/p/rashomon"},
		{"plugin, a quote in the path", true, "/opt/it's/rashomon", nil, slot.SelfName},
		{"plugin, no path", true, "", errors.New("none"), slot.SelfName},
	} {
		executablePath = func() (string, error) { return c.path, c.err }
		if got := selfWords(c.plugin); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestStopContinue_TheLineIsFiledUnderTheProjectAtV5: the steer line's project
// follows the record scope, as the prompt's does.
func TestStopContinue_TheLineIsFiledUnderTheProjectAtV5(t *testing.T) {
	e := newContinueEnv(t)
	e.edit("p1", "t1")
	e.stop("p1", "Done.", false)
	if len(e.routed) != 1 || e.routed[0].Project != baseline.Key(e.cwd) {
		t.Errorf("routed %+v, want project %q", e.routed, baseline.Key(e.cwd))
	}
}
