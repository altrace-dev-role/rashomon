package payload

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// TestPayload_ClassNamesAreDistinctWords: every act class has a word of its
// own, so an event read back says which kind of act it was, and a class this
// package does not know is "other" rather than a number or nothing.
func TestPayload_ClassNamesAreDistinctWords(t *testing.T) {
	want := map[trace.ActClass]string{
		trace.ActOther: "other", trace.ActExec: "exec", trace.ActExecControl: "exec_control",
		trace.ActEdit: "edit", trace.ActWrite: "write", trace.ActRead: "read",
		trace.ActSearch: "search", trace.ActFetch: "fetch", trace.ActDelegate: "delegate",
		trace.ActPlan: "plan", trace.ActAsk: "ask", trace.ActExternal: "external",
		trace.ActExternal + 1: "other",
	}
	for c, w := range want {
		if got := ClassName(c); got != w {
			t.Errorf("ClassName(%d) = %q, want %q", c, got, w)
		}
	}
}

// TestPayload_EventHoldsTheBody: an event built around a body gives the same
// body back, with the vocabulary's own names on the wire.
func TestPayload_EventHoldsTheBody(t *testing.T) {
	one := 1
	call := FromStep(&trace.CallStep{ID: "c1", Tool: "Shell", Class: trace.ActExec, Command: "make test",
		Paths: []string{"a.txt"}, Changes: []trace.Change{{Path: "a.txt", Old: "x", New: "y"}}})
	in := Body{Cwd: "/w", Prompt: "fix it", Call: call, Result: &Result{CallID: "c1", Outcome: Failed, Exit: &one}}
	e, err := Event(events.Agent{Name: "codex"}, events.ActFailed, "", "s1", in)
	if err != nil {
		t.Fatalf("Event: %v", err)
	}
	if e.Kind != events.ActFailed || e.Session != "s1" || e.Agent.Name != "codex" || e.Seq != 0 || e.At != 0 {
		t.Errorf("event = %+v; want the kind, session and agent given, seq and time left to the recorder", e)
	}
	want := `{"cwd":"/w","prompt":"fix it","call":{"id":"c1","tool":"Shell","class":"exec","command":"make test","paths":["a.txt"],"changes":[{"path":"a.txt","old":"x","new":"y"}]},"result":{"call_id":"c1","outcome":"failed","exit":1}}`
	if string(e.Payload) != want {
		t.Errorf("payload = %s\nwant      %s", e.Payload, want)
	}
	back, err := Of(e)
	if err != nil || !reflect.DeepEqual(back, in) {
		t.Errorf("Of = %+v, %v\nwant %+v", back, err, in)
	}
}

// TestPayload_AnUnsetOutcomeIsUnknown: a result nobody gave an outcome reads
// as unknown on both sides of the wire, never as a success.
func TestPayload_AnUnsetOutcomeIsUnknown(t *testing.T) {
	e, err := Event(events.Agent{}, events.ActLanded, "", "s", Body{Result: &Result{CallID: "c"}})
	if err != nil {
		t.Fatalf("Event: %v", err)
	}
	if want := `{"result":{"call_id":"c","outcome":"unknown"}}`; string(e.Payload) != want {
		t.Errorf("payload = %s, want %s", e.Payload, want)
	}
	b, err := Of(events.Event{Payload: json.RawMessage(`{"result":{"call_id":"c"}}`)})
	if err != nil || b.Result == nil || b.Result.Outcome != Unknown {
		t.Errorf("a result with no outcome read as %+v, %v; want unknown", b.Result, err)
	}
}

// TestPayload_RefusesWhatIsNotAnEvent: a kind or form outside the vocabulary
// builds nothing, and a payload that is not a body is an error rather than an
// empty body a consumer would take for "nothing happened". An event with no
// payload has an empty body.
func TestPayload_RefusesWhatIsNotAnEvent(t *testing.T) {
	for _, k := range []struct {
		kind events.Kind
		form string
	}{{"tool_ran", ""}, {events.Boundary, "startup"}, {events.Prompt, events.Compact}} {
		if e, err := Event(events.Agent{}, k.kind, k.form, "s", Body{}); !errors.Is(err, ErrVocabulary) {
			t.Errorf("Event(%q, %q) = %+v, %v; want ErrVocabulary", k.kind, k.form, e, err)
		}
	}
	if _, err := Of(events.Event{Payload: json.RawMessage(`["cwd"]`)}); !errors.Is(err, ErrPayload) {
		t.Errorf("Of an array = %v, want ErrPayload", err)
	}
	if b, err := Of(events.Event{}); err != nil || !reflect.DeepEqual(b, Body{}) {
		t.Errorf("Of no payload = %+v, %v; want the empty body", b, err)
	}
	if e, err := Event(events.Agent{}, events.SessionEnd, "", "s", Body{}); err != nil || e.Payload != nil {
		t.Errorf("an empty body = %s, %v; want no payload", e.Payload, err)
	}
}

// TestPayload_AReplyAsksForOneThing: each reply is read as the one thing it
// asks for; two at once is refused, because an agent that honours one of them
// would leave the caller recording both as delivered.
func TestPayload_AReplyAsksForOneThing(t *testing.T) {
	for r, want := range map[Reply]Ask{
		{}: AskNothing, {Continue: "x"}: AskContinue, {Deny: "x"}: AskDeny, {Context: "x"}: AskContext,
	} {
		if got, err := r.Ask(); got != want || err != nil {
			t.Errorf("%+v asks %d, %v; want %d", r, got, err, want)
		}
	}
	for _, r := range []Reply{{Continue: "x", Deny: "y"}, {Deny: "x", Context: "y"}, {Continue: "x", Context: "y"}} {
		if _, err := r.Ask(); !errors.Is(err, ErrMixed) {
			t.Errorf("%+v: %v, want ErrMixed", r, err)
		}
	}
}

// TestPayload_AnActEndsAsTheSourceSays: only a call the source calls failed is a
// failed act; no verdict is not a failure, and is not a success either.
func TestPayload_AnActEndsAsTheSourceSays(t *testing.T) {
	for o, want := range map[Outcome]events.Kind{
		Failed: events.ActFailed, Succeeded: events.ActLanded, Unknown: events.ActLanded, "": events.ActLanded,
	} {
		if got := (Result{Outcome: o}).Kind(); got != want {
			t.Errorf("a result %q makes %q, want %q", o, got, want)
		}
	}
}

// TestPayload_EventName: the command line names the event, the payload may, and
// a payload that arrived on another event's command is refused.
func TestPayload_EventName(t *testing.T) {
	for _, c := range []struct{ line, named, want string }{{"A", "", "A"}, {"", "A", "A"}, {"A", "A", "A"}, {"", "", ""}} {
		if got, err := EventName(c.line, c.named); got != c.want || err != nil {
			t.Errorf("EventName(%q, %q) = %q, %v; want %q", c.line, c.named, got, err, c.want)
		}
	}
	if _, err := EventName("A", "B"); !errors.Is(err, ErrHook) {
		t.Errorf("a B payload on the A command = %v, want ErrHook", err)
	}
}

// TestPayload_CountsACompactionOnce: of the reports an agent makes of one
// compaction, the one with no phase counts. Another boundary is no compaction,
// and an event whose body does not read is not known to be one.
func TestPayload_CountsACompactionOnce(t *testing.T) {
	for _, c := range []struct {
		name    string
		kind    events.Kind
		form    string
		payload string
		want    bool
	}{
		{"the one report an agent makes", events.Boundary, events.Compact, "", true},
		{"a report with words and no phase", events.Boundary, events.Compact, `{"reason":"auto"}`, true},
		{"about to run", events.Boundary, events.Compact, `{"phase":"before"}`, false},
		{"ran, and told again after", events.Boundary, events.Compact, `{"phase":"after"}`, false},
		{"a phase nobody defined", events.Boundary, events.Compact, `{"phase":"during"}`, false},
		{"a body that does not read", events.Boundary, events.Compact, `[`, false},
		{"a clear", events.Boundary, events.Clear, "", false},
		{"a resume", events.Boundary, events.Resume, "", false},
		{"a stop", events.Stop, "", "", false},
		{"no boundary at all", events.ActLanded, events.Compact, "", false},
	} {
		if got := Counts(events.Event{Kind: c.kind, Form: c.form, Payload: []byte(c.payload)}); got != c.want {
			t.Errorf("%s: Counts = %v, want %v", c.name, got, c.want)
		}
	}
}
