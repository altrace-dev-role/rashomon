// Package payload is the body of a canonical event (events.Event.Payload) and
// the reply a hook gives, in field names no agent owns. An agent's adapter
// (internal/hookio/codex, cursor, gemini) fills a Body from its own words and
// renders a Reply into them, so the engine that joins what a session was told
// with what it did (internal/gad) and the wrapper that watches a session with
// no hooks (internal/wrap) read one form whatever the agent was.
package payload

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// Body is an event's payload. A field the source did not carry is left out,
// never guessed.
type Body struct {
	// Cwd is the directory the agent was working in.
	Cwd string `json:"cwd,omitempty"`
	// Transcript is the session file the agent names, on this machine.
	Transcript string `json:"transcript,omitempty"`
	Model      string `json:"model,omitempty"`
	// Turn is the agent's id for the turn, where it has one.
	Turn string `json:"turn,omitempty"`
	// Subagent is the id of the subagent the event came from or is about.
	Subagent string `json:"subagent,omitempty"`
	// Prompt is what the person sent. It is in memory for the consumer to
	// read; what of it is kept is the record's decision, not the adapter's.
	Prompt string `json:"prompt,omitempty"`
	// Message is the agent's last message: its own account, never evidence.
	Message string `json:"message,omitempty"`
	// Continued is true on a stop that follows a continuation a hook asked
	// for, so a hook that asks once can tell the second stop from the first.
	Continued bool `json:"continued,omitempty"`
	// Pending is true on a stop that left work running in the background.
	Pending bool `json:"pending,omitempty"`
	// Reason is the source's own word for why the session or turn ended.
	Reason string `json:"reason,omitempty"`
	// Phase says which side of a compaction a compact boundary is on.
	Phase  Phase   `json:"phase,omitempty"`
	Call   *Call   `json:"call,omitempty"`
	Result *Result `json:"result,omitempty"`
}

// Phase is a compact boundary's side. An agent that reports one compaction
// more than once sends one boundary without a phase, the one a count reads.
type Phase string

const (
	// PhaseOnce: the one report of this compaction a count may read.
	PhaseOnce Phase = ""
	// PhaseBefore: the compaction is about to run and may still not.
	PhaseBefore Phase = "before"
	// PhaseAfter: the compaction ran; another report of it follows.
	PhaseAfter Phase = "after"
)

// Counts reports whether e is the one report of a compaction that a count reads,
// so an agent that reports a compaction three times has had one, as has an agent
// that reports it once. It is the only rule for this: what counts compactions,
// or acts on one, asks here and never reads the form alone.
//
// It reads e and nothing before it. An agent whose installed hooks send the
// reports with a phase and not the one without has compactions this does not
// count. A body that does not read is not known to be a report that counts.
func Counts(e events.Event) bool {
	if e.Kind != events.Boundary || e.Form != events.Compact {
		return false
	}
	b, err := Of(e)
	return err == nil && b.Phase == PhaseOnce
}

// Call is a tool call, in the words of trace.CallStep.
type Call struct {
	ID    string `json:"id,omitempty"`
	Tool  string `json:"tool"`
	Class string `json:"class"`
	// Command and Dir are an exec call's command line and the directory it
	// runs in, "" when the call names none.
	Command string   `json:"command,omitempty"`
	Dir     string   `json:"dir,omitempty"`
	Paths   []string `json:"paths,omitempty"`
	Changes []Change `json:"changes,omitempty"`
}

// Change is one replacement an edit makes; Old is "" for a whole file.
type Change struct {
	Path string `json:"path"`
	Old  string `json:"old,omitempty"`
	New  string `json:"new,omitempty"`
}

// Outcome is how a call ended as far as the source says.
type Outcome string

const (
	// Unknown: the source reports that the call ended and not how. It is
	// the zero value's meaning too, so an adapter that sets nothing claims
	// nothing.
	Unknown   Outcome = "unknown"
	Succeeded Outcome = "ok"
	Failed    Outcome = "failed"
)

// Result is what came back from a call.
type Result struct {
	CallID  string  `json:"call_id,omitempty"`
	Outcome Outcome `json:"outcome"`
	// Exit is a command's exit status, nil when the source does not give it.
	Exit *int `json:"exit,omitempty"`
	// Denied is true when the call was refused rather than run.
	Denied bool   `json:"denied,omitempty"`
	Error  string `json:"error,omitempty"`
	Output string `json:"output,omitempty"`
}

// Kind is the act event a result makes: failed when the source says the call
// failed, landed otherwise. A call that ended with no verdict landed.
func (r Result) Kind() events.Kind {
	if r.Outcome == Failed {
		return events.ActFailed
	}
	return events.ActLanded
}

// ErrHook reports a hook payload an adapter cannot place: not an object, with
// no session, or another event's than the command line it arrived on.
var ErrHook = errors.New("payload: hook input")

// EventName is the event a hook payload is of: the installed command line's
// word, or the payload's own when the line gives none. The two must agree when
// both are there.
func EventName(line, named string) (string, error) {
	switch {
	case line == "":
		return named, nil
	case named != "" && named != line:
		return "", fmt.Errorf("%w: a %s payload on the %s command", ErrHook, named, line)
	}
	return line, nil
}

// ErrVocabulary reports a kind and form outside the canonical vocabulary.
var ErrVocabulary = errors.New("payload: not a canonical event")

// ErrPayload reports a payload that is not a Body.
var ErrPayload = errors.New("payload: not a canonical body")

// ClassName is the word a Call carries for a trace act class; a class this
// package does not know is "other".
func ClassName(c trace.ActClass) string {
	switch c {
	case trace.ActExec:
		return "exec"
	case trace.ActExecControl:
		return "exec_control"
	case trace.ActEdit:
		return "edit"
	case trace.ActWrite:
		return "write"
	case trace.ActRead:
		return "read"
	case trace.ActSearch:
		return "search"
	case trace.ActFetch:
		return "fetch"
	case trace.ActDelegate:
		return "delegate"
	case trace.ActPlan:
		return "plan"
	case trace.ActAsk:
		return "ask"
	case trace.ActExternal:
		return "external"
	}
	return "other"
}

// FromStep is a trace call as an event's Call, so a call read from a hook and
// the same call read from the session file say the same thing.
func FromStep(c *trace.CallStep) *Call {
	out := &Call{ID: c.ID, Tool: c.Tool, Class: ClassName(c.Class), Command: c.Command, Paths: c.Paths}
	for _, ch := range c.Changes {
		out.Changes = append(out.Changes, Change(ch))
	}
	return out
}

// Event builds a canonical event around b. Its seq, time and repository are
// left for the recorder, which is the only one that knows them.
func Event(agent events.Agent, kind events.Kind, form, session string, b Body) (events.Event, error) {
	if !events.Known(kind, form) {
		return events.Event{}, fmt.Errorf("%w: kind %q form %q", ErrVocabulary, kind, form)
	}
	if b.Result != nil && b.Result.Outcome == "" {
		r := *b.Result
		r.Outcome = Unknown
		b.Result = &r
	}
	raw, err := json.Marshal(b)
	if err != nil {
		return events.Event{}, err
	}
	if string(raw) == "{}" {
		raw = nil
	}
	return events.Event{Kind: kind, Form: form, Session: session, Agent: agent, Payload: raw}, nil
}

// Of decodes an event's body. An event with no payload has an empty one.
func Of(e events.Event) (Body, error) {
	var b Body
	if len(e.Payload) == 0 {
		return b, nil
	}
	if err := json.Unmarshal(e.Payload, &b); err != nil {
		return Body{}, fmt.Errorf("%w: %v", ErrPayload, err)
	}
	if b.Result != nil && b.Result.Outcome == "" {
		b.Result.Outcome = Unknown
	}
	return b, nil
}
