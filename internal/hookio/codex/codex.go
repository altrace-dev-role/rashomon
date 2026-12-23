// Package codex reads and answers the hooks of OpenAI's Codex CLI and installs
// them. It is the one place Codex's hook names and payload keys are known:
// Decode turns a payload into the canonical event (events.Event), Render turns a
// canonical reply into the JSON Codex reads, and the installer writes the
// entries of ~/.codex/hooks.json or a repository's .codex/hooks.json.
package codex

import (
	"encoding/json"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	tracecodex "github.com/altrace-dev-role/rashomon/internal/trace/codex"
)

// Name is the agent's name, in the installed command and on its events.
const Name = "codex"

// Events are the hooks this adapter reads.
func Events() []string {
	return []string{"SessionStart", "SessionEnd", "UserPromptSubmit", "PreToolUse", "PostToolUse",
		"PreCompact", "PostCompact", "SubagentStart", "SubagentStop", "Stop"}
}

// Installed are the hooks an install writes, in order: those whose reply can
// carry what this program has to say. Codex asks the person to approve each hook,
// and a hook with nothing to answer would start a process at every call for it.
func Installed() []string {
	return []string{"SessionStart", "SubagentStart", "UserPromptSubmit", "PostToolUse"}
}

// EventKind maps a hook event and, for SessionStart, its source to the canonical
// kind and form. One compaction reaches Codex's hooks three times: PreCompact,
// PostCompact and a SessionStart whose source is compact. All three are the
// compact boundary, and the body's Phase tells them apart; the last has none and
// is the one a count reads and the only one that can carry context. ok is false
// for an event this adapter does not map.
func EventKind(event, source string) (kind events.Kind, form string, ok bool) {
	switch event {
	case "SessionStart":
		switch source {
		case events.Compact, events.Resume, events.Clear:
			return events.Boundary, source, true
		}
		return events.SessionStart, source, true
	case "SessionEnd":
		return events.SessionEnd, "", true
	case "UserPromptSubmit":
		return events.Prompt, "", true
	case "PreToolUse":
		return events.ActDeclared, "", true
	case "PostToolUse":
		return events.ActLanded, "", true
	case "PreCompact", "PostCompact":
		return events.Boundary, events.Compact, true
	case "SubagentStart":
		return events.Boundary, events.SubagentStart, true
	case "SubagentStop":
		return events.Boundary, events.SubagentStop, true
	case "Stop":
		return events.Stop, "", true
	}
	return "", "", false
}

// native is the part of a Codex hook payload the adapter reads.
type native struct {
	Event           string          `json:"hook_event_name"`
	SessionID       string          `json:"session_id"`
	TurnID          string          `json:"turn_id"`
	Transcript      string          `json:"transcript_path"`
	Cwd             string          `json:"cwd"`
	Model           string          `json:"model"`
	Source          string          `json:"source"`
	Reason          string          `json:"reason"`
	Trigger         string          `json:"trigger"`
	Prompt          string          `json:"prompt"`
	AgentID         string          `json:"agent_id"`
	AgentTranscript string          `json:"agent_transcript_path"`
	StopHookActive  bool            `json:"stop_hook_active"`
	LastMessage     string          `json:"last_assistant_message"`
	ToolName        string          `json:"tool_name"`
	ToolUseID       string          `json:"tool_use_id"`
	ToolInput       json.RawMessage `json:"tool_input"`
	ToolResponse    json.RawMessage `json:"tool_response"`
}

// Decode reads one hook payload into its canonical event. event is the one the
// installed command names; "" takes the payload's own word. ok is false, with no
// error, for an event this adapter does not map. A landed act whose result says
// it failed is a failed act. The event's seq, time and
// repository are the recorder's to set.
func Decode(event string, raw []byte) (e events.Event, ok bool, err error) {
	var in native
	if err := json.Unmarshal(raw, &in); err != nil {
		return events.Event{}, false, fmt.Errorf("%w: %v", payload.ErrHook, err)
	}
	if event, err = payload.EventName(event, in.Event); err != nil {
		return events.Event{}, false, err
	}
	kind, form, ok := EventKind(event, in.Source)
	if !ok {
		return events.Event{}, false, nil
	}
	if in.SessionID == "" {
		return events.Event{}, false, fmt.Errorf("%w: %s names no session", payload.ErrHook, event)
	}
	b := body(event, &in)
	if b.Result != nil {
		kind = b.Result.Kind()
	}
	e, err = payload.Event(events.Agent{Name: Name}, kind, form, in.SessionID, b)
	return e, err == nil, err
}

func body(event string, in *native) payload.Body {
	b := payload.Body{Cwd: in.Cwd, Transcript: in.Transcript, Model: in.Model, Turn: in.TurnID,
		Subagent: in.AgentID, Prompt: in.Prompt, Message: in.LastMessage, Continued: in.StopHookActive, Reason: in.Reason}
	switch event {
	case "PreCompact":
		b.Phase, b.Reason = payload.PhaseBefore, in.Trigger
	case "PostCompact":
		b.Phase, b.Reason = payload.PhaseAfter, in.Trigger
	case "SubagentStop":
		if in.AgentTranscript != "" {
			b.Transcript = in.AgentTranscript
		}
	case "PreToolUse", "PostToolUse":
		c := &trace.CallStep{ID: in.ToolUseID, Tool: in.ToolName, Class: tracecodex.ActClass(in.ToolName), Input: in.ToolInput}
		tracecodex.Fill(c)
		b.Call = payload.FromStep(c)
		if event == "PostToolUse" {
			b.Result = result(c, in.ToolResponse)
		}
	}
	return b
}

// result is what a PostToolUse says of its call. Codex sends the hook for a
// command that failed as for one that passed, and gives its output with no exit
// status, so a command's outcome is unknown here: the rollout has it. A patch
// answers in Codex's own words, which say whether it was applied.
func result(c *trace.CallStep, response json.RawMessage) *payload.Result {
	var text string
	if json.Unmarshal(response, &text) != nil {
		text = string(response)
	}
	r := &payload.Result{CallID: c.ID, Outcome: payload.Unknown, Output: text}
	if c.Class != trace.ActEdit {
		return r
	}
	v := tracecodex.Judge(text)
	r.Exit, r.Denied = v.Exit, v.Denied != trace.DeniedNone
	switch {
	case v.Failed:
		r.Outcome, r.Error = payload.Failed, text
	case v.Exit != nil:
		r.Outcome = payload.Succeeded
	}
	return r
}
