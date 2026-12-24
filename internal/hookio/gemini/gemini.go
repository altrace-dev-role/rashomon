// Package gemini reads and answers the hooks of Google's Antigravity and its
// command line, and installs them. It is the one place that agent's hook names
// and payload keys are known: Decode turns a payload into the canonical event
// (events.Event), Render turns a canonical reply into the JSON the agent reads,
// and the installer writes one key of ~/.gemini/config/hooks.json or a
// repository's .agents/hooks.json.
//
// The agent has no hook for a compaction, so whether something it was told
// earlier is still in front of it cannot be known from its events.
package gemini

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	tracegemini "github.com/altrace-dev-role/rashomon/internal/trace/gemini"
)

// Name is the agent's name, in the installed command and on its events.
const Name = "gemini"

// Events are the hooks this adapter reads.
func Events() []string {
	return []string{"SessionStart", "PreInvocation", "PreToolUse", "PostToolUse", "Stop"}
}

// Installed are the hooks an install writes, in order: those whose reply can
// carry what this program has to say.
func Installed() []string { return []string{"SessionStart", "PreInvocation"} }

// native is the part of a hook payload the adapter reads.
type native struct {
	Event        string   `json:"hookEventName"`
	Conversation string   `json:"conversationId"`
	Workspaces   []string `json:"workspacePaths"`
	Cwd          string   `json:"cwd"`
	Transcript   string   `json:"transcriptPath"`
	Model        string   `json:"modelName"`
	LastInput    string   `json:"lastUserInput"`

	// Invocation counts the model calls of a turn from 0; nil when the
	// payload does not say.
	Invocation *int `json:"invocationNum"`

	ToolCall struct {
		ID   string          `json:"id"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"toolCall"`
	// Step is the step the call is made at; nil when the payload does not say,
	// which is not step 0.
	Step *int `json:"stepIdx"`

	Error        string `json:"error"`
	Termination  string `json:"terminationReason"`
	FullyIdle    *bool  `json:"fullyIdle"`
	Continuation bool   `json:"continuationActive"`
}

// kind is the canonical kind of a payload, "" for one that is no event: the hook
// before a model call runs before every one, and only the first of a turn has a
// prompt behind it.
func (in *native) kind(event string) events.Kind {
	switch event {
	case "SessionStart":
		return events.SessionStart
	case "PreInvocation":
		if in.Invocation != nil && *in.Invocation == 0 {
			return events.Prompt
		}
	case "PreToolUse":
		return events.ActDeclared
	case "PostToolUse":
		return events.ActLanded
	case "Stop":
		if in.Termination == "ERROR" || in.Error != "" {
			return events.StopFailed
		}
		return events.Stop
	}
	return ""
}

// Decode reads one hook payload into its canonical event. event is the one the
// installed command names; "" takes the payload's own word, which an older
// version does not give. ok is false, with no error, for an event this adapter
// does not map and for a model call inside a turn. A landed act whose result
// says it failed is a failed act. The event's seq, time and repository are the
// recorder's to set.
func Decode(event string, raw []byte) (e events.Event, ok bool, err error) {
	var in native
	if err := json.Unmarshal(raw, &in); err != nil {
		return events.Event{}, false, fmt.Errorf("%w: %v", payload.ErrHook, err)
	}
	if event, err = payload.EventName(event, in.Event); err != nil {
		return events.Event{}, false, err
	}
	kind := in.kind(event)
	if kind == "" {
		return events.Event{}, false, nil
	}
	if in.Conversation == "" {
		return events.Event{}, false, fmt.Errorf("%w: %s names no conversation", payload.ErrHook, event)
	}
	b := body(event, &in)
	if b.Result != nil {
		kind = b.Result.Kind()
	}
	e, err = payload.Event(events.Agent{Name: Name}, kind, "", in.Conversation, b)
	return e, err == nil, err
}

func body(event string, in *native) payload.Body {
	b := payload.Body{Cwd: in.Cwd, Transcript: in.Transcript, Model: in.Model}
	if b.Cwd == "" && len(in.Workspaces) == 1 {
		b.Cwd = in.Workspaces[0]
	}
	switch event {
	case "PreInvocation":
		b.Prompt = in.LastInput
	case "Stop":
		b.Reason, b.Continued = in.Termination, in.Continuation
		b.Pending = in.FullyIdle != nil && !*in.FullyIdle
	case "PreToolUse", "PostToolUse":
		c := &trace.CallStep{ID: in.ToolCall.ID, Tool: in.ToolCall.Name, Class: tracegemini.ActClass(in.ToolCall.Name), Input: in.ToolCall.Args}
		// A call with no id is named by its step, which the hook before it
		// and the hook after it both give. One with no step either has no
		// name: every such call would share step 0's, and an answer would be
		// joined to a call it is not of.
		if c.ID == "" && in.Step != nil {
			c.ID = "step-" + strconv.Itoa(*in.Step)
		}
		tracegemini.Fill(c)
		b.Call = payload.FromStep(c)
		if c.Class == trace.ActExec {
			b.Call.Dir = tracegemini.Dir(c.Input)
		}
		if event == "PostToolUse" {
			b.Result = result(c, in.Error)
		}
	}
	return b
}

// result is what a PostToolUse says of its call: an error when it failed. A
// command with none has no verdict, since one still running in the background
// has none either. The words of a command's error are its exit status.
func result(c *trace.CallStep, failure string) *payload.Result {
	r := &payload.Result{CallID: c.ID, Outcome: payload.Succeeded, Error: failure}
	switch {
	case failure != "":
		r.Outcome = payload.Failed
		if s, ok := strings.CutPrefix(failure, "exit status "); ok && c.Class == trace.ActExec {
			if code, err := strconv.Atoi(s); err == nil {
				r.Exit = &code
			}
		}
	case c.Class == trace.ActExec:
		r.Outcome = payload.Unknown
	}
	return r
}
