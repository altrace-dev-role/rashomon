package codex

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/install"
)

// TestCodexHook_EveryInstalledEventIsCanonical: each hook installed maps to a
// kind and form of the vocabulary, a source that hands state over is a boundary
// of that form, and a hook this adapter does not know maps to nothing.
func TestCodexHook_EveryInstalledEventIsCanonical(t *testing.T) {
	want := map[string]string{
		"SessionStart": "session_start startup", "SessionEnd": "session_end ", "UserPromptSubmit": "prompt ",
		"PreToolUse": "act_declared ", "PostToolUse": "act_landed ", "PreCompact": "boundary compact",
		"PostCompact": "boundary compact", "SubagentStart": "boundary subagent_start",
		"SubagentStop": "boundary subagent_stop", "Stop": "stop ",
	}
	if len(Events()) != len(want) {
		t.Fatalf("Events() = %q, want the %d of the order", Events(), len(want))
	}
	for _, e := range Events() {
		kind, form, ok := EventKind(e, "startup")
		if got := string(kind) + " " + form; !ok || got != want[e] || !events.Known(kind, form) {
			t.Errorf("EventKind(%s) = %q, %v; want %q", e, got, ok, want[e])
		}
	}
	for _, src := range []string{events.Compact, events.Resume, events.Clear} {
		if kind, form, ok := EventKind("SessionStart", src); kind != events.Boundary || form != src || !ok {
			t.Errorf("a session start from %s = %s %s %v, want that boundary", src, kind, form, ok)
		}
	}
	if kind, _, ok := EventKind("PermissionRequest", ""); ok {
		t.Errorf("PermissionRequest maps to %s, want nothing", kind)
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

const common = `"session_id":"s1","transcript_path":"/r.jsonl","cwd":"/w","model":"m1","permission_mode":"default"`

// TestCodexHook_DecodesEachPayload: what each hook says comes out under the
// canonical names, and Codex's own key names do not.
func TestCodexHook_DecodesEachPayload(t *testing.T) {
	base := payload.Body{Cwd: "/w", Transcript: "/r.jsonl", Model: "m1"}
	with := func(f func(*payload.Body)) payload.Body { b := base; f(&b); return b }
	for _, c := range []struct {
		event, raw string
		want       payload.Body
	}{
		{"SessionStart", `"source":"startup"`, base},
		{"UserPromptSubmit", `"turn_id":"t1","prompt":"fix it"`, with(func(b *payload.Body) { b.Turn, b.Prompt = "t1", "fix it" })},
		{"Stop", `"turn_id":"t1","stop_hook_active":true,"last_assistant_message":"done"`,
			with(func(b *payload.Body) { b.Turn, b.Continued, b.Message = "t1", true, "done" })},
		{"Stop", `"last_assistant_message":null`, base},
		{"SessionEnd", `"reason":"other"`, with(func(b *payload.Body) { b.Reason = "other" })},
		{"PreCompact", `"trigger":"auto"`, with(func(b *payload.Body) { b.Reason, b.Phase = "auto", payload.PhaseBefore })},
		{"PostCompact", `"trigger":"manual"`, with(func(b *payload.Body) { b.Reason, b.Phase = "manual", payload.PhaseAfter })},
		{"SessionStart", `"source":"compact"`, base},
		{"SubagentStart", `"agent_id":"a1","agent_type":"worker"`, with(func(b *payload.Body) { b.Subagent = "a1" })},
		{"SubagentStop", `"agent_id":"a1","agent_transcript_path":"/sub.jsonl","last_assistant_message":"ok"`,
			with(func(b *payload.Body) { b.Subagent, b.Transcript, b.Message = "a1", "/sub.jsonl", "ok" })},
		{"PreToolUse", `"tool_name":"Bash","tool_use_id":"c1","tool_input":{"command":"make"}`,
			with(func(b *payload.Body) {
				b.Call = &payload.Call{ID: "c1", Tool: "Bash", Class: "exec", Command: "make"}
			})},
		{"PreToolUse", `"tool_name":"apply_patch","tool_use_id":"c2","tool_input":{"command":"*** Begin Patch\n*** Delete File: a.txt\n*** End Patch\n"}`,
			with(func(b *payload.Body) {
				b.Call = &payload.Call{ID: "c2", Tool: "apply_patch", Class: "edit", Paths: []string{"a.txt"}}
			})},
	} {
		e, got := decode(t, c.event, "{"+common+","+c.raw+"}")
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s\n got %+v\nwant %+v", c.event, c.raw, got, c.want)
		}
		if e.Session != "s1" || e.Agent.Name != Name {
			t.Errorf("%s: session %q of agent %q", c.event, e.Session, e.Agent.Name)
		}
		for _, k := range []string{"tool_input", "transcript_path", "hook_event_name", "session_id", "tool_use_id"} {
			if strings.Contains(string(e.Payload), `"`+k+`"`) {
				t.Errorf("%s: the canonical payload holds the agent's key %s: %s", c.event, k, e.Payload)
			}
		}
	}
}

// TestCodexHook_ALandedCallHasNoVerdict: Codex sends PostToolUse for a command
// that failed as for one that passed and gives no exit status, so the outcome is
// unknown. Codex's own error text for a patch is the one failure it states.
func TestCodexHook_ALandedCallHasNoVerdict(t *testing.T) {
	post := func(tool, response string) *payload.Result {
		e, b := decode(t, "PostToolUse", `{`+common+`,"tool_name":"`+tool+`","tool_use_id":"c1","tool_input":{"command":"make"},"tool_response":`+response+`}`)
		if b.Call == nil || b.Call.Tool != tool || b.Result == nil {
			t.Fatalf("body = %+v; want the call and its result", b)
		}
		if want := b.Result.Kind(); e.Kind != want {
			t.Errorf("%s %s is a %s, want %s", tool, response, e.Kind, want)
		}
		return b.Result
	}
	if r := post("Bash", `"make: *** Error 1"`); r.Outcome != payload.Unknown || r.Exit != nil || r.CallID != "c1" || r.Output != "make: *** Error 1" {
		t.Errorf("result = %+v; want unknown, with the output", r)
	}
	const refusal = `"apply_patch verification failed: Failed to find expected lines in a.go"`
	if r := post("apply_patch", refusal); r.Outcome != payload.Failed {
		t.Errorf("a refused patch = %+v, want failed", r)
	}
	if r := post("Bash", refusal); r.Outcome != payload.Unknown {
		t.Errorf("a command that prints a refusal = %+v, want unknown", r)
	}
	if r := post("Bash", `"Exit code: 1\nOutput:\n"`); r.Outcome != payload.Unknown {
		t.Errorf("a command that prints an exit status = %+v, want unknown", r)
	}
	if r := post("apply_patch", `"{\"output\":\"Success\",\"metadata\":{\"exit_code\":0}}"`); r.Outcome != payload.Succeeded {
		t.Errorf("an applied patch = %+v, want ok", r)
	}
	if r := post("mcp__a__b", `{"content":[]}`); r.Outcome != payload.Unknown || r.Output != `{"content":[]}` {
		t.Errorf("an object response = %+v; want unknown and its JSON as the output", r)
	}
}

// TestCodexHook_DecodeRefusals: the payload's own event name must be the one the
// command line gives when both are there; an event this adapter does not map is
// not an error; a payload that is not an object, or has no session, is.
func TestCodexHook_DecodeRefusals(t *testing.T) {
	if _, _, err := Decode("Stop", []byte(`{"session_id":"s","hook_event_name":"PreToolUse"}`)); err == nil {
		t.Error("a PreToolUse payload under the Stop command was read as a stop")
	}
	if _, b := decode(t, "Stop", `{"session_id":"s","transcript_path":null}`); b.Transcript != "" {
		t.Errorf("a null transcript = %q, want none", b.Transcript)
	}
	if e, ok, err := Decode("", []byte(`{"session_id":"s","hook_event_name":"Stop"}`)); !ok || err != nil || e.Kind != events.Stop {
		t.Errorf("a payload that names its event = %+v, %v, %v; want a stop", e, ok, err)
	}
	if _, ok, err := Decode("Interrupt", []byte(`{"session_id":"s"}`)); ok || err != nil {
		t.Errorf("an unmapped event = %v, %v; want not ok and no error", ok, err)
	}
	for _, raw := range []string{``, `[]`, `{"session_id":`, `{"cwd":"/w"}`} {
		if _, ok, err := Decode("Stop", []byte(raw)); ok || err == nil {
			t.Errorf("Decode(%q) = %v, %v; want an error", raw, ok, err)
		}
	}
}

// TestCodexHook_RendersOnlyWhatTheEventCarries: each reply goes out in the form
// its event reads, a reply the event has no channel for is ErrNoChannel and no
// bytes, and nothing to say is no bytes, never a decision to allow.
func TestCodexHook_RendersOnlyWhatTheEventCarries(t *testing.T) {
	cont, deny, ctx := payload.Reply{Continue: "run the tests"}, payload.Reply{Deny: "protected"}, payload.Reply{Context: "note"}
	context := func(e string) string {
		return `{"hookSpecificOutput":{"hookEventName":"` + e + `","additionalContext":"note"}}`
	}
	want := map[string][3]string{ // continue, deny, context
		"Stop":         {`{"decision":"block","reason":"run the tests"}`},
		"SubagentStop": {`{"decision":"block","reason":"run the tests"}`},
		"PreToolUse": {1: `{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"protected"}}`,
			2: context("PreToolUse")},
		"PostToolUse": {2: context("PostToolUse")}, "SessionStart": {2: context("SessionStart")},
		"SubagentStart": {2: context("SubagentStart")}, "UserPromptSubmit": {2: context("UserPromptSubmit")},
	}
	for _, e := range Events() {
		for i, r := range []payload.Reply{cont, deny, ctx} {
			got, err := Render(e, r)
			if w := want[e][i]; string(got) != w || errors.Is(err, payload.ErrNoChannel) != (w == "") {
				t.Errorf("Render(%s, %+v) = %s, %v\nwant %q", e, r, got, err, w)
			}
		}
		if got, err := Render(e, payload.Reply{}); len(got) != 0 || err != nil {
			t.Errorf("Render(%s, nothing) = %q, %v; want no bytes", e, got, err)
		}
	}
	if _, err := Render("PreToolUse", payload.Reply{Deny: "a", Context: "b"}); !errors.Is(err, payload.ErrMixed) {
		t.Errorf("two asks at once = %v, want ErrMixed", err)
	}
}

var spec = install.Spec{Executable: "/opt/rashomon", InstallID: "0123456789abcdef0123456789abcdef"}

// TestCodexHook_ConfigIsWhatCodexReads: a fresh file has one group per event
// that can carry a note, with one command and a timeout in seconds, and a matcher
// for the tool that changes files on the one hook of a tool.
func TestCodexHook_ConfigIsWhatCodexReads(t *testing.T) {
	raw, err := HooksConfig(spec)
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Hooks map[string][]struct {
			Matcher *string
			Hooks   []struct {
				Type, Command string
				Timeout       int
			}
		}
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	if len(file.Hooks) != len(Installed()) || len(Installed()) == 0 {
		t.Fatalf("%d events in the file, want %d", len(file.Hooks), len(Installed()))
	}
	for _, e := range Installed() {
		if out, err := Render(e, payload.Reply{Context: "note"}); err != nil || len(out) == 0 {
			t.Errorf("%s is installed and can say nothing: %v", e, err)
		}
		g := file.Hooks[e]
		if len(g) != 1 || len(g[0].Hooks) != 1 {
			t.Errorf("%s: %+v, want one group of one hook", e, g)
			continue
		}
		h := g[0].Hooks[0]
		if want := "/opt/rashomon hook --agent codex --event " + e + " --install " + spec.InstallID; h.Type != "command" || h.Command != want {
			t.Errorf("%s runs %q (%s), want %q", e, h.Command, h.Type, want)
		}
		if h.Timeout < 1 || h.Timeout > 10 {
			t.Errorf("%s: timeout %d", e, h.Timeout)
		}
		if tool := e == "PostToolUse"; (g[0].Matcher != nil) != tool || tool && *g[0].Matcher != "apply_patch" {
			t.Errorf("%s: matcher %v", e, g[0].Matcher)
		}
	}
}

// TestCodexHook_InstallKeepsTheirHooks: an install into a file with the person's
// hooks keeps their bytes, a second one returns the same bytes and no change,
// and a removal gives back the file there was.
func TestCodexHook_InstallKeepsTheirHooks(t *testing.T) {
	const theirs = "{\n  \"hooks\": {\n    \"Stop\": [\n      {\"hooks\": [{\"type\": \"command\", \"command\": \"say done\"}]}\n    ]\n  }\n}\n"
	out, changed, err := Apply([]byte(theirs), spec)
	if err != nil || !changed || !strings.Contains(string(out), `{"hooks": [{"type": "command", "command": "say done"}]}`) {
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
	if back, n, err := Remove([]byte(theirs), spec, false); string(back) != theirs || n != 0 || err != nil {
		t.Errorf("Remove with nothing of ours = %d, %v\n%s", n, err, back)
	}
	if _, _, err := Apply([]byte(`{"hooks":[]}`), spec); err == nil {
		t.Error("Apply wrote into a file whose hooks are not an object")
	}
}

// TestCodexHook_Paths: the person's file follows CODEX_HOME when it is set.
func TestCodexHook_Paths(t *testing.T) {
	sep := string(os.PathSeparator)
	j := func(p ...string) string { return strings.Join(p, sep) }
	if got, want := UserPath(j("", "h"), ""), j("", "h", ".codex", "hooks.json"); got != want {
		t.Errorf("UserPath = %q, want %q", got, want)
	}
	if got, want := UserPath(j("", "h"), j("", "ch")), j("", "ch", "hooks.json"); got != want {
		t.Errorf("UserPath with CODEX_HOME = %q, want %q", got, want)
	}
	if got, want := ProjectPath(j("", "r")), j("", "r", ".codex", "hooks.json"); got != want {
		t.Errorf("ProjectPath = %q, want %q", got, want)
	}
}
