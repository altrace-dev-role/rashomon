package cursor

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestCursorHook_EveryInstalledEventIsCanonical: each hook installed maps to a
// kind and form of the vocabulary, a stop on an error is a failed stop, and a
// hook this adapter does not know maps to nothing.
func TestCursorHook_EveryInstalledEventIsCanonical(t *testing.T) {
	want := map[string]string{
		"sessionStart": "session_start ", "sessionEnd": "session_end ", "beforeSubmitPrompt": "prompt ",
		"beforeReadFile": "act_declared ", "beforeShellExecution": "act_declared ", "beforeMCPExecution": "act_declared ",
		"preToolUse": "act_declared ", "afterFileEdit": "act_landed ", "postToolUse": "act_landed ",
		"postToolUseFailure": "act_failed ", "preCompact": "boundary compact", "subagentStart": "boundary subagent_start",
		"subagentStop": "boundary subagent_stop", "stop": "stop ",
	}
	if len(Events()) != len(want) {
		t.Fatalf("Events() = %q, want %d", Events(), len(want))
	}
	for _, e := range Events() {
		kind, form, ok := EventKind(e, "completed")
		if got := string(kind) + " " + form; !ok || got != want[e] || !events.Known(kind, form) {
			t.Errorf("EventKind(%s) = %q, %v; want %q", e, got, ok, want[e])
		}
	}
	for status, want := range map[string]events.Kind{"error": events.StopFailed, "aborted": events.Stop} {
		if kind, _, ok := EventKind("stop", status); kind != want || !ok {
			t.Errorf("a stop with status %s = %s, want %s", status, kind, want)
		}
	}
	if kind, _, ok := EventKind("afterAgentThought", ""); ok {
		t.Errorf("afterAgentThought maps to %s, want nothing", kind)
	}
}

func decode(t *testing.T, event, raw string) (events.Event, payload.Body) {
	t.Helper()
	e, ok, err := Decode(event, []byte(raw))
	if err != nil || !ok {
		t.Fatalf("Decode(%s) = %v, %v", event, ok, err)
	}
	b, err := payload.Of(e)
	if err != nil {
		t.Fatal(err)
	}
	return e, b
}

const common = `"conversation_id":"s1","generation_id":"g1","model":"m1","cursor_version":"3.1","workspace_roots":["/w"],"user_email":"someone@example.com"`

// TestCursorHook_DecodesEachPayload: what each hook says comes out under the
// canonical names. Cursor's own key names, the person's address and the content
// of a file about to be read do not.
func TestCursorHook_DecodesEachPayload(t *testing.T) {
	base := payload.Body{Cwd: "/w", Model: "m1", Turn: "g1"}
	with := func(f func(*payload.Body)) payload.Body { b := base; f(&b); return b }
	call := func(c payload.Call) payload.Body { return with(func(b *payload.Body) { b.Call = &c }) }
	edit := []payload.Change{{Path: "/w/a", Old: "o", New: "n"}}
	for _, c := range []struct {
		event, raw string
		want       payload.Body
	}{
		{"sessionStart", `"session_id":"s1","composer_mode":"agent","transcript_path":null`, base},
		{"sessionEnd", `"reason":"user_close"`, with(func(b *payload.Body) { b.Reason = "user_close" })},
		{"beforeSubmitPrompt", `"prompt":"fix it","transcript_path":"/t.jsonl"`, with(func(b *payload.Body) { b.Prompt, b.Transcript = "fix it", "/t.jsonl" })},
		{"beforeReadFile", `"file_path":"/w/a","content":"SECRET"`, call(payload.Call{Tool: "Read", Class: "read", Paths: []string{"/w/a"}})},
		{"beforeShellExecution", `"command":"make","cwd":"/w/sub","sandbox":false`,
			with(func(b *payload.Body) {
				b.Cwd, b.Call = "/w/sub", &payload.Call{Tool: "Shell", Class: "exec", Command: "make", Dir: "/w/sub"}
			})},
		{"beforeMCPExecution", `"tool_name":"read","tool_input":"{\"path\":\"/etc\"}","mcp_server_name":"fs","command":"npx fs"`,
			call(payload.Call{Tool: "MCP:read", Class: "external"})},
		{"preToolUse", `"tool_name":"Write","tool_use_id":"c1\nd1","tool_input":{"file_path":"/w/a","content":"n"}`,
			call(payload.Call{ID: "c1\nd1", Tool: "Write", Class: "write", Paths: []string{"/w/a"}, Changes: []payload.Change{{Path: "/w/a", New: "n"}}})},
		{"afterFileEdit", `"file_path":"/w/a","edits":[{"old_string":"o","new_string":"n"}]`,
			with(func(b *payload.Body) {
				b.Call = &payload.Call{Tool: "Write", Class: "edit", Paths: []string{"/w/a"}, Changes: edit}
				b.Result = &payload.Result{Outcome: payload.Succeeded}
			})},
		{"preCompact", `"trigger":"auto","message_count":45`, with(func(b *payload.Body) { b.Reason = "auto" })},
		{"subagentStart", `"subagent_id":"a1","task":"look","parent_conversation_id":"s1"`, with(func(b *payload.Body) { b.Subagent = "a1" })},
		{"subagentStop", `"subagent_id":"a1","status":"completed","summary":"ok","loop_count":1,"agent_transcript_path":"/sub.jsonl"`,
			with(func(b *payload.Body) {
				b.Subagent, b.Reason, b.Message, b.Continued, b.Transcript = "a1", "completed", "ok", true, "/sub.jsonl"
			})},
		{"stop", `"status":"completed","loop_count":0`, with(func(b *payload.Body) { b.Reason = "completed" })},
		{"stop", `"status":"error","loop_count":2`, with(func(b *payload.Body) { b.Reason, b.Continued = "error", true })},
	} {
		e, got := decode(t, c.event, "{"+common+","+c.raw+"}")
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s\n got %+v\nwant %+v", c.event, c.raw, got, c.want)
		}
		if e.Session != "s1" || e.Agent != (events.Agent{Name: Name, Version: "3.1"}) {
			t.Errorf("%s: session %q of agent %+v", c.event, e.Session, e.Agent)
		}
		for _, k := range []string{"example.com", "SECRET", `"tool_input"`, `"conversation_id"`, `"hook_event_name"`} {
			if strings.Contains(string(e.Payload), k) {
				t.Errorf("%s: the canonical payload holds %s: %s", c.event, k, e.Payload)
			}
		}
	}
}

// TestCursorHook_ASubagentsEventSaysWhoseItIs: a subagent's hook names its
// parent's conversation, which is the session the event is filed under, so the
// event carries the subagent's id, or its own conversation where the hook
// gives no id: without one a subagent's act reads as the parent's own. A hook
// of the parent's about a subagent it names keeps that name, and a hook with
// no parent names no subagent. Break: name a subagent on the two subagent
// hooks alone.
func TestCursorHook_ASubagentsEventSaysWhoseItIs(t *testing.T) {
	for _, c := range []struct {
		name, event, raw string
		session, want    string
	}{
		{"a subagent's act", "preToolUse", `"conversation_id":"child","parent_conversation_id":"s1","tool_name":"Shell","tool_input":{"command":"make"}`, "s1", "child"},
		{"a subagent's act that failed", "postToolUseFailure", `"conversation_id":"child","parent_conversation_id":"s1","tool_name":"Shell","error_message":"no"`, "s1", "child"},
		{"a subagent's file edit", "afterFileEdit", `"conversation_id":"child","parent_conversation_id":"s1","file_path":"/w/a","edits":[]`, "s1", "child"},
		{"a subagent's stop", "stop", `"conversation_id":"child","parent_conversation_id":"s1","status":"completed"`, "s1", "child"},
		{"a subagent's act that names it", "preToolUse", `"conversation_id":"child","parent_conversation_id":"s1","subagent_id":"a1","tool_name":"Read"`, "s1", "a1"},
		{"a subagent's own end", "subagentStop", `"conversation_id":"child","parent_conversation_id":"s1","subagent_id":"a1","status":"completed"`, "s1", "a1"},
		{"a subagent's own end with no id", "subagentStop", `"conversation_id":"child","parent_conversation_id":"s1","status":"completed"`, "s1", "child"},
		{"the parent's hook of a subagent's start", "subagentStart", `"conversation_id":"s1","parent_conversation_id":"s1","subagent_id":"a1"`, "s1", "a1"},
		{"a hook that names itself as its parent", "preToolUse", `"conversation_id":"s1","parent_conversation_id":"s1","tool_name":"Read"`, "s1", ""},
		{"the parent's own act", "preToolUse", `"conversation_id":"s1","tool_name":"Read"`, "s1", ""},
	} {
		e, b := decode(t, c.event, "{"+c.raw+"}")
		if e.Session != c.session || b.Subagent != c.want {
			t.Errorf("%s: session %q, subagent %q; want %q and %q", c.name, e.Session, b.Subagent, c.session, c.want)
		}
	}
}

// TestCursorHook_AHookThatNamesNoFileNamesNoPath: the hook before a file is
// read and the one after a file is edited name the file. One that names none
// gives a call with no path, not one whose path is the empty word, and an edit
// to no file is no change that can be placed. Break: list the file's name
// whatever it is.
func TestCursorHook_AHookThatNamesNoFileNamesNoPath(t *testing.T) {
	for _, c := range []struct {
		event, raw string
		paths      []string
		changes    int
	}{
		{"beforeReadFile", `"content":"x"`, nil, 0},
		{"beforeReadFile", `"file_path":"","content":"x"`, nil, 0},
		{"beforeReadFile", `"file_path":"/w/a"`, []string{"/w/a"}, 0},
		{"afterFileEdit", `"edits":[{"old_string":"o","new_string":"n"}]`, nil, 0},
		{"afterFileEdit", `"file_path":"","edits":[{"old_string":"o","new_string":"n"}]`, nil, 0},
		{"afterFileEdit", `"file_path":"/w/a","edits":[{"old_string":"o","new_string":"n"}]`, []string{"/w/a"}, 1},
	} {
		e, b := decode(t, c.event, "{"+common+","+c.raw+"}")
		if b.Call == nil || !reflect.DeepEqual(b.Call.Paths, c.paths) || len(b.Call.Changes) != c.changes {
			t.Errorf("%s %s: call %+v; want paths %q and %d changes", c.event, c.raw, b.Call, c.paths, c.changes)
		}
		if strings.Contains(string(e.Payload), `""`) {
			t.Errorf("%s %s: the canonical payload holds an empty word: %s", c.event, c.raw, e.Payload)
		}
	}
}

// TestCursorHook_EditsAreReadToABound (W11-A1-L7): a file edit's changes are
// read one at a time and no more than trace.MaxList of them, and a list of
// another shape costs the changes and not the event. Break: decode the list
// with the payload.
func TestCursorHook_EditsAreReadToABound(t *testing.T) {
	one := `{"old_string":"o","new_string":"n"}`
	many := "[" + strings.Repeat(one+",", trace.MaxList) + one + "]"
	for edits, want := range map[string]int{many: trace.MaxList, `{"old_string":"o"}`: 0, `[7,` + one + `]`: 1, `null`: 0} {
		_, b := decode(t, "afterFileEdit", "{"+common+`,"file_path":"/w/a","edits":`+edits+"}")
		if b.Call == nil || len(b.Call.Changes) != want || !reflect.DeepEqual(b.Call.Paths, []string{"/w/a"}) {
			t.Errorf("edits %.40s: %d changes wanted, call %.200s", edits, want, fmt.Sprintf("%+v", b.Call))
		}
	}
}

// TestCursorHook_AnActEndsByItsExitStatus: a command's exit status is in its
// output and decides it, with no status it is unknown; another tool's postToolUse
// is sent for a success only; a failure hook is a failed act, and says when the
// call was refused.
func TestCursorHook_AnActEndsByItsExitStatus(t *testing.T) {
	n := func(i int) *int { return &i }
	for _, c := range []struct {
		event, raw string
		kind       events.Kind
		want       payload.Result
	}{
		{"postToolUse", `"tool_name":"Shell","tool_output":"{\"exitCode\":0,\"stdout\":\"ok\"}"`, events.ActLanded, payload.Result{Outcome: payload.Succeeded, Exit: n(0), Output: "ok"}},
		{"postToolUse", `"tool_name":"Shell","tool_output":"{\"exitCode\":1,\"stdout\":\"a\",\"stderr\":\"b\"}"`, events.ActFailed, payload.Result{Outcome: payload.Failed, Exit: n(1), Output: "ab"}},
		{"postToolUse", `"tool_name":"Shell","tool_output":"{\"stdout\":\"exitCode 0\"}"`, events.ActLanded, payload.Result{Outcome: payload.Unknown, Output: "exitCode 0"}},
		{"postToolUse", `"tool_name":"Shell","tool_output":"text"`, events.ActLanded, payload.Result{Outcome: payload.Unknown, Output: "text"}},
		{"postToolUse", `"tool_name":"MCP:read","tool_output":"{\"exitCode\":1}"`, events.ActLanded, payload.Result{Outcome: payload.Succeeded, Output: `{"exitCode":1}`}},
		{"postToolUseFailure", `"tool_name":"Shell","error_message":"timed out","failure_type":"timeout"`, events.ActFailed, payload.Result{Outcome: payload.Failed, Error: "timed out"}},
		{"postToolUseFailure", `"tool_name":"Delete","error_message":"no","failure_type":"permission_denied"`, events.ActFailed, payload.Result{Outcome: payload.Failed, Error: "no", Denied: true}},
	} {
		c.want.CallID = "c1"
		e, b := decode(t, c.event, "{"+common+`,"tool_use_id":"c1",`+c.raw+"}")
		if e.Kind != c.kind || b.Call == nil || b.Result == nil || !reflect.DeepEqual(*b.Result, c.want) {
			t.Errorf("%s %s = %s %s\nwant %s %+v", c.event, c.raw, e.Kind, e.Payload, c.kind, c.want)
		}
	}
}

// TestCursorHook_Refusals: a payload of another event, one with no conversation
// and one that is no object are refused; an event this adapter does not map is
// not an error; two workspace roots do not say which one the agent is in.
func TestCursorHook_Refusals(t *testing.T) {
	if _, _, err := Decode("stop", []byte(`{"conversation_id":"s","hook_event_name":"preToolUse"}`)); !errors.Is(err, payload.ErrHook) {
		t.Errorf("a preToolUse payload under the stop command = %v, want ErrHook", err)
	}
	if e, ok, err := Decode("", []byte(`{"conversation_id":"s","hook_event_name":"stop"}`)); !ok || err != nil || e.Kind != events.Stop {
		t.Errorf("a payload that names its event = %+v, %v, %v; want a stop", e, ok, err)
	}
	if _, ok, err := Decode("workspaceOpen", []byte(`{}`)); ok || err != nil {
		t.Errorf("an unmapped event = %v, %v; want not ok and no error", ok, err)
	}
	for _, raw := range []string{``, `[]`, `{"workspace_roots":["/w"]}`} {
		if _, ok, err := Decode("stop", []byte(raw)); ok || !errors.Is(err, payload.ErrHook) {
			t.Errorf("Decode(%q) = %v, %v; want ErrHook", raw, ok, err)
		}
	}
	if _, b := decode(t, "stop", `{"conversation_id":"s","workspace_roots":["/a","/b"]}`); b.Cwd != "" {
		t.Errorf("two roots gave the directory %q, want none", b.Cwd)
	}
}

// TestCursorHook_RendersOnlyWhatTheEventCarries: a reply goes out in the form
// its event reads or not at all, and with nothing to say a hook that can stop
// an act prints no bytes, never a decision to allow.
func TestCursorHook_RendersOnlyWhatTheEventCarries(t *testing.T) {
	const follow, both = `{"followup_message":"go on"}`, `{"permission":"deny","user_message":"no","agent_message":"no"}`
	const user, ctx = `{"permission":"deny","user_message":"no"}`, `{"additional_context":"note"}`
	want := map[string][4]string{ // continue, deny, context, nothing
		"stop": {follow, "", "", "{}"}, "subagentStop": {follow, "", "", "{}"},
		"beforeShellExecution": {1: both}, "beforeMCPExecution": {1: both}, "preToolUse": {1: both},
		"beforeReadFile": {1: user}, "subagentStart": {1: user}, "beforeSubmitPrompt": {},
		"sessionStart": {2: ctx, 3: "{}"}, "postToolUse": {2: ctx, 3: "{}"}, "postToolUseFailure": {2: ctx, 3: "{}"},
		"sessionEnd": {3: "{}"}, "afterFileEdit": {3: "{}"}, "preCompact": {3: "{}"},
	}
	if len(Events()) == 0 {
		t.Fatal("no events")
	}
	for _, e := range Events() {
		for i, r := range []payload.Reply{{Continue: "go on"}, {Deny: "no"}, {Context: "note"}, {}} {
			got, err := Render(e, r)
			if w := want[e][i]; string(got) != w || errors.Is(err, payload.ErrNoChannel) != (w == "" && i < 3) {
				t.Errorf("Render(%s, %+v) = %s, %v\nwant %q", e, r, got, err, w)
			}
		}
	}
	if _, err := Render("preToolUse", payload.Reply{Deny: "a", Context: "b"}); !errors.Is(err, payload.ErrMixed) {
		t.Errorf("two asks at once = %v, want ErrMixed", err)
	}
}

var spec = install.Spec{Executable: "/opt/rashomon", InstallID: "0123456789abcdef0123456789abcdef"}

type file struct {
	Version int
	Hooks   map[string][]struct {
		Command, Matcher string
		Timeout          int
		FailClosed       *bool
	}
}

func config(t *testing.T) file {
	t.Helper()
	raw, err := HooksConfig(spec)
	if err != nil {
		t.Fatal(err)
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	return f
}

// TestCursorHook_ConfigIsWhatCursorReads: a fresh file has the version Cursor
// requires and one entry per event, none of which blocks an act when it fails.
func TestCursorHook_ConfigIsWhatCursorReads(t *testing.T) {
	f := config(t)
	if f.Version != 1 || len(f.Hooks) != len(Installed()) || len(Installed()) == 0 {
		t.Fatalf("version %d, %d events; want 1 and %d", f.Version, len(f.Hooks), len(Installed()))
	}
	for _, e := range Installed() {
		h := f.Hooks[e]
		if len(h) != 1 {
			t.Errorf("%s: %+v, want one entry", e, h)
			continue
		}
		if want := "/opt/rashomon hook --agent cursor --event " + e + " --install " + spec.InstallID; h[0].Command != want {
			t.Errorf("%s runs %q, want %q", e, h[0].Command, want)
		}
		if h[0].Timeout < 1 || h[0].Timeout > 10 || h[0].FailClosed != nil {
			t.Errorf("%s: %+v", e, h[0])
		}
	}
}

// TestCursorHook_OnlyAnEditIsAnswered: Cursor runs the hook after every tool, and
// the one installed is for the tools that change a file, each of which it reads
// as an edit; every event installed can carry a note.
func TestCursorHook_OnlyAnEditIsAnswered(t *testing.T) {
	f := config(t)
	for _, e := range Installed() {
		if out, err := Render(e, payload.Reply{Context: "note"}); err != nil || len(out) == 0 {
			t.Errorf("%s is installed and can say nothing: %v", e, err)
		}
	}
	h := f.Hooks["postToolUse"]
	if len(h) != 1 {
		t.Fatalf("postToolUse: %+v, want one entry", h)
	}
	takes := regexp.MustCompile(h[0].Matcher)
	for tool, want := range map[string]bool{"Write": true, "StrReplace": true, "EditNotebook": true, "Delete": true,
		"Shell": false, "Read": false, "Task": false, "MCP:Write": false} {
		if got := takes.MatchString(tool); got != want {
			t.Errorf("%s runs the hook: %v, want %v", tool, got, want)
		}
	}
}

// TestCursorHook_InstallKeepsTheirHooks: an install keeps the person's bytes and
// adds the version only where there is none, a second one changes nothing, a
// removal gives back the file, and a version this adapter does not know is left
// alone.
func TestCursorHook_InstallKeepsTheirHooks(t *testing.T) {
	const theirs = "{\n  \"version\": 1,\n  \"hooks\": {\n    \"stop\": [\n      {\"command\": \"say done\", \"loop_limit\": 10}\n    ]\n  }\n}\n"
	out, changed, err := Apply([]byte(theirs), spec)
	if err != nil || !changed || !strings.Contains(string(out), `{"command": "say done", "loop_limit": 10}`) {
		t.Fatalf("Apply = %v, %v\n%s", changed, err, out)
	}
	if again, changed, err := Apply(out, spec); changed || err != nil || string(again) != string(out) {
		t.Errorf("a second Apply = %v, %v; want the same bytes", changed, err)
	}
	if missing, err := Missing(out, spec); len(missing) != 0 || err != nil {
		t.Errorf("Missing after an install = %q, %v", missing, err)
	}
	if missing, err := Missing([]byte(theirs), spec); len(missing) != len(Installed()) || len(missing) == 0 || err != nil {
		t.Errorf("Missing before one = %q, %v; want every event", missing, err)
	}
	if back, n, err := Remove(out, spec, false); string(back) != theirs || n != len(Installed()) || err != nil {
		t.Errorf("Remove = %d, %v\n%s\nwant the file as it was", n, err, back)
	}
	const bare = "{\n  \"hooks\": {}\n}\n"
	out, _, err = Apply([]byte(bare), spec)
	var f file
	if err != nil || json.Unmarshal(out, &f) != nil || f.Version != 1 || len(f.Hooks) != len(Installed()) {
		t.Errorf("Apply to a file with no version = %v\n%s", err, out)
	}
	if _, _, err := Apply([]byte(`{"version":2,"hooks":{}}`), spec); !errors.Is(err, ErrVersion) || ErrVersion == nil {
		t.Errorf("Apply to a version 2 file = %v, want ErrVersion", err)
	}
}

// TestCursorHook_Paths: the person's file and a repository's.
func TestCursorHook_Paths(t *testing.T) {
	if got, want := UserPath("h"), filepath.Join("h", ".cursor", "hooks.json"); got != want {
		t.Errorf("UserPath = %q, want %q", got, want)
	}
	if got, want := ProjectPath("r"), filepath.Join("r", ".cursor", "hooks.json"); got != want {
		t.Errorf("ProjectPath = %q, want %q", got, want)
	}
}
