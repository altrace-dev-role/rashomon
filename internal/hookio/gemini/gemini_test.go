package gemini

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/install"
)

func decode(t *testing.T, event, raw string) (events.Event, payload.Body) {
	t.Helper()
	e, ok, err := Decode(event, []byte(raw))
	if err != nil || !ok {
		t.Fatalf("Decode(%s, %s) = %v, %v", event, raw, ok, err)
	}
	b, err := payload.Of(e)
	if err != nil {
		t.Fatal(err)
	}
	return e, b
}

const common = `"conversationId":"s1","workspacePaths":["/w"],"transcriptPath":"/t.jsonl","modelName":"m1","cwd":"/w/sub","lastUserInput":"fix it"`

// TestGeminiHook_DecodesEachPayload: what each hook says comes out under the
// canonical kinds and names. A model call's hook is a prompt only at the start
// of a turn, and only there is what the person said theirs to report; a stop on
// an error is a failed stop.
func TestGeminiHook_DecodesEachPayload(t *testing.T) {
	base := payload.Body{Cwd: "/w/sub", Transcript: "/t.jsonl", Model: "m1"}
	with := func(f func(*payload.Body)) payload.Body { b := base; f(&b); return b }
	run := payload.Call{ID: "c1", Tool: "run_command", Class: "exec", Command: "make", Dir: "/x"}
	const runs = `"toolCall":{"id":"c1","name":"run_command","args":{"CommandLine":"make","Cwd":"/x"}},"stepIdx":19`
	one := 1
	for _, c := range []struct {
		event, raw string
		kind       events.Kind
		want       payload.Body
	}{
		{"SessionStart", `"hookEventName":"SessionStart"`, events.SessionStart, base},
		{"PreInvocation", `"invocationNum":0,"initialNumSteps":1`, events.Prompt, with(func(b *payload.Body) { b.Prompt = "fix it" })},
		{"PreToolUse", runs, events.ActDeclared, with(func(b *payload.Body) { b.Call = &run })},
		{"PostToolUse", runs, events.ActLanded, with(func(b *payload.Body) {
			b.Call, b.Result = &run, &payload.Result{CallID: "c1", Outcome: payload.Unknown}
		})},
		{"PostToolUse", runs + `,"error":"exit status 1"`, events.ActFailed, with(func(b *payload.Body) {
			b.Call, b.Result = &run, &payload.Result{CallID: "c1", Outcome: payload.Failed, Exit: &one, Error: "exit status 1"}
		})},
		{"PostToolUse", `"toolCall":{"name":"write_file","args":{"Path":"/w/a","Content":"n"}},"stepIdx":7`, events.ActLanded, with(func(b *payload.Body) {
			b.Call = &payload.Call{ID: "step-7", Tool: "write_file", Class: "write", Paths: []string{"/w/a"}, Changes: []payload.Change{{Path: "/w/a", New: "n"}}}
			b.Result = &payload.Result{CallID: "step-7", Outcome: payload.Succeeded}
		})},
		{"PostToolUse", `"toolCall":{"name":"read_file","args":{"Path":"/a"}},"stepIdx":8,"error":"exit status 1"`, events.ActFailed, with(func(b *payload.Body) {
			b.Call = &payload.Call{ID: "step-8", Tool: "read_file", Class: "read", Paths: []string{"/a"}}
			b.Result = &payload.Result{CallID: "step-8", Outcome: payload.Failed, Error: "exit status 1"}
		})},
		{"Stop", `"terminationReason":"NO_TOOL_CALL","error":"","fullyIdle":true`, events.Stop, with(func(b *payload.Body) { b.Reason = "NO_TOOL_CALL" })},
		{"Stop", `"terminationReason":"NO_TOOL_CALL","fullyIdle":false,"continuationActive":true`, events.Stop,
			with(func(b *payload.Body) { b.Reason, b.Pending, b.Continued = "NO_TOOL_CALL", true, true })},
		{"Stop", `"terminationReason":"USER_CANCELED"`, events.Stop, with(func(b *payload.Body) { b.Reason = "USER_CANCELED" })},
		{"Stop", `"terminationReason":"ERROR"`, events.StopFailed, with(func(b *payload.Body) { b.Reason = "ERROR" })},
		{"Stop", `"terminationReason":"model_stop","error":"boom"`, events.StopFailed, with(func(b *payload.Body) { b.Reason = "model_stop" })},
	} {
		e, got := decode(t, c.event, "{"+common+","+c.raw+"}")
		if e.Kind != c.kind || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %s\n got %s %+v\nwant %s %+v", c.event, c.raw, e.Kind, got, c.kind, c.want)
		}
		if e.Session != "s1" || e.Agent.Name != Name || strings.Contains(string(e.Payload), "toolCall") {
			t.Errorf("%s: session %q of %q: %s", c.event, e.Session, e.Agent.Name, e.Payload)
		}
	}
}

// TestGeminiHook_ACallWithNoIDAndNoStepHasNoName: a call the hook gives no id
// is named by its step, which the hooks before and after it share; step 0 is
// a step. A payload with neither names no call, so the calls of such payloads
// are not all one call, and an answer says so too. Break: read a missing step
// as step 0.
func TestGeminiHook_ACallWithNoIDAndNoStepHasNoName(t *testing.T) {
	const writes = `"toolCall":{"name":"write_file","args":{"Path":"/w/a","Content":"n"}}`
	for raw, want := range map[string]string{
		writes:                  "",
		writes + `,"stepIdx":0`: "step-0",
		writes + `,"stepIdx":7`: "step-7",
		`"toolCall":{"id":"c1","name":"write_file","args":{}}`:             "c1",
		`"toolCall":{"id":"c1","name":"write_file","args":{}},"stepIdx":7`: "c1",
	} {
		for _, event := range []string{"PreToolUse", "PostToolUse"} {
			_, b := decode(t, event, "{"+common+","+raw+"}")
			if b.Call == nil || b.Call.ID != want || (b.Result != nil && b.Result.CallID != want) || (b.Result != nil) != (event == "PostToolUse") {
				t.Errorf("%s %s: call %+v, result %+v; want the id %q on both", event, raw, b.Call, b.Result, want)
			}
		}
	}
}

// TestGeminiHook_Refusals: a model call inside a turn is no event; a payload of
// another event, with no conversation or no object is refused; an older payload
// gives no directory, and one workspace says which it is.
func TestGeminiHook_Refusals(t *testing.T) {
	for event, raw := range map[string]string{
		"PreInvocation": `{"conversationId":"s","invocationNum":3}`, "PostInvocation": `{"conversationId":"s","invocationNum":0}`,
	} {
		if _, ok, err := Decode(event, []byte(raw)); ok || err != nil {
			t.Errorf("%s %s = %v, %v; want not ok and no error", event, raw, ok, err)
		}
	}
	if _, ok, err := Decode("PreInvocation", []byte(`{"conversationId":"s"}`)); ok || err != nil {
		t.Errorf("a model call that does not say which it is = %v, %v; want no event", ok, err)
	}
	for _, raw := range []string{``, `[]`, `{"cwd":"/w"}`, `{"conversationId":"s","hookEventName":"PreToolUse"}`} {
		if _, ok, err := Decode("Stop", []byte(raw)); ok || !errors.Is(err, payload.ErrHook) {
			t.Errorf("Decode(%q) = %v, %v; want ErrHook", raw, ok, err)
		}
	}
	for roots, want := range map[string]string{`["/w"]`: "/w", `["/a","/b"]`: "", `[]`: ""} {
		if _, b := decode(t, "Stop", `{"conversationId":"s","workspacePaths":`+roots+`}`); b.Cwd != want {
			t.Errorf("workspaces %s gave the directory %q, want %q", roots, b.Cwd, want)
		}
	}
}

// TestGeminiHook_RendersOnlyWhatTheEventCarries: output is read strictly, so each
// reply is exactly the keys its event has. With nothing to say the tool gate
// prints no bytes, since a decision it leaves out is taken as allow.
func TestGeminiHook_RendersOnlyWhatTheEventCarries(t *testing.T) {
	const inject = `{"injectSteps":[{"systemMessage":{"systemMessage":"note"}}]}`
	want := map[string][4]string{ // continue, deny, context, nothing
		"SessionStart": {2: inject, 3: "{}"}, "PreInvocation": {2: inject, 3: "{}"},
		"PreToolUse": {1: `{"decision":"deny","reason":"no"}`}, "PostToolUse": {3: "{}"},
		"Stop": {0: `{"decision":"continue","reason":"go on"}`, 3: "{}"},
	}
	if len(Events()) != len(want) {
		t.Fatalf("Events() = %q, want %d", Events(), len(want))
	}
	for _, e := range Events() {
		for i, r := range []payload.Reply{{Continue: "go on"}, {Deny: "no"}, {Context: "note"}, {}} {
			got, err := Render(e, r)
			if w := want[e][i]; string(got) != w || errors.Is(err, payload.ErrNoChannel) != (w == "" && i < 3) {
				t.Errorf("Render(%s, %+v) = %s, %v\nwant %q", e, r, got, err, w)
			}
		}
	}
	if _, err := Render("Stop", payload.Reply{Continue: "a", Context: "b"}); !errors.Is(err, payload.ErrMixed) {
		t.Errorf("two asks at once = %v, want ErrMixed", err)
	}
}

var spec = install.Spec{Executable: "/opt/rashomon", InstallID: "0123456789abcdef0123456789abcdef"}

type handler struct {
	Type, Command string
	Timeout       int
}

// TestGeminiHook_ConfigIsWhatAntigravityReads: everything sits under one key of
// ours, one handler for each event that can carry a note.
func TestGeminiHook_ConfigIsWhatAntigravityReads(t *testing.T) {
	raw, err := HooksConfig(spec)
	if err != nil {
		t.Fatal(err)
	}
	var f map[string]map[string][]handler
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
	if len(f) != 1 || len(f["rashomon"]) != len(Installed()) || len(Installed()) == 0 {
		t.Fatalf("file = %+v, want one key with %d events", f, len(Installed()))
	}
	for _, e := range Installed() {
		g := f["rashomon"][e]
		if len(g) != 1 {
			t.Errorf("%s: %+v, want one entry", e, g)
			continue
		}
		if out, err := Render(e, payload.Reply{Context: "note"}); err != nil || len(out) == 0 {
			t.Errorf("%s is installed and can say nothing: %v", e, err)
		}
		h := g[0]
		if want := "/opt/rashomon hook --agent gemini --event " + e + " --install " + spec.InstallID; h.Command != want || h.Type != "command" || h.Timeout < 1 || h.Timeout > 10 {
			t.Errorf("%s: %+v, want %q", e, h, want)
		}
	}
}

// TestGeminiHook_InstallKeepsTheirHooks: other tools' keys keep their bytes; a
// second install changes nothing; a moved program is refreshed; a removal gives
// back the file; an edited entry is refused.
func TestGeminiHook_InstallKeepsTheirHooks(t *testing.T) {
	const theirs = "{\n  \"claude-mem\": {\"Stop\": [{\"command\": \"mem stop\"}]}\n}\n"
	out, changed, err := Apply([]byte(theirs), spec)
	if err != nil || !changed || !strings.Contains(string(out), `"claude-mem": {"Stop": [{"command": "mem stop"}]}`) {
		t.Fatalf("Apply = %v, %v\n%s", changed, err, out)
	}
	if again, changed, err := Apply(out, spec); changed || err != nil || string(again) != string(out) {
		t.Errorf("a second Apply = %v, %v; want the same bytes", changed, err)
	}
	moved := spec
	moved.Executable = "/new/rashomon"
	if again, changed, err := Apply(out, moved); !changed || err != nil || strings.Contains(string(again), "/opt/") || !strings.Contains(string(again), "mem stop") {
		t.Errorf("an Apply of a moved program = %v, %v\n%s", changed, err, again)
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
	var modified *install.ErrModified
	edited := []byte(strings.Replace(string(out), `"timeout": `, `"timeout": 9`, 1))
	if _, _, err := Apply(edited, spec); !errors.As(err, &modified) {
		t.Errorf("Apply over an edited entry = %v, want ErrModified", err)
	}
	if _, _, err := Remove(edited, spec, false); !errors.As(err, &modified) {
		t.Errorf("Remove of an edited entry = %v, want ErrModified", err)
	}
	if back, n, err := Remove(edited, spec, true); string(back) != theirs || n != len(Installed()) || err != nil {
		t.Errorf("a forced Remove = %d, %v\n%s\nwant the file as it was", n, err, back)
	}
	if _, _, err := Apply([]byte(`{"rashomon":[]}`), spec); err == nil {
		t.Error("Apply wrote into a key that is not an object")
	}
}

// TestGeminiHook_TheirSwitchIsKept: a person who turned our hooks off keeps them
// off through an install, and every event is then missing: none of them runs.
func TestGeminiHook_TheirSwitchIsKept(t *testing.T) {
	out, _, err := Apply([]byte("{\n  \"rashomon\": {\"enabled\": false}\n}\n"), spec)
	if err != nil || !strings.Contains(string(out), `"enabled": false`) {
		t.Fatalf("Apply = %v\n%s", err, out)
	}
	if missing, err := Missing(out, spec); len(missing) != len(Installed()) || len(missing) == 0 || err != nil {
		t.Errorf("Missing with the hooks off = %q, %v; want every event", missing, err)
	}
}

// TestGeminiHook_Paths: the person's file and a repository's.
func TestGeminiHook_Paths(t *testing.T) {
	if got, want := UserPath("h"), filepath.Join("h", ".gemini", "config", "hooks.json"); got != want {
		t.Errorf("UserPath = %q, want %q", got, want)
	}
	if got, want := ProjectPath("r"), filepath.Join("r", ".agents", "hooks.json"); got != want {
		t.Errorf("ProjectPath = %q, want %q", got, want)
	}
}
