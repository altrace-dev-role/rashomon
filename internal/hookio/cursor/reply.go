package cursor

import (
	"encoding/json"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/events/payload"
)

type output struct {
	Followup     string `json:"followup_message,omitempty"`
	Permission   string `json:"permission,omitempty"`
	UserMessage  string `json:"user_message,omitempty"`
	AgentMessage string `json:"agent_message,omitempty"`
	Context      string `json:"additional_context,omitempty"`
}

// Render is the JSON Cursor reads for a reply on an event. With nothing to say
// it is an empty object, but for the hooks that can stop what they are asked
// about, where it is no bytes: Cursor blocks on an answer there that is not what
// it expects, and an answer that allows can pass over the person's own approval.
// A reply the event has no channel for is payload.ErrNoChannel.
func Render(event string, r payload.Reply) ([]byte, error) {
	ask, err := r.Ask()
	if err != nil {
		return nil, err
	}
	var out output
	switch {
	case ask == payload.AskNothing:
		if gates(event) {
			return nil, nil
		}
	case ask == payload.AskContinue && (event == "stop" || event == "subagentStop"):
		out.Followup = r.Continue
	case ask == payload.AskDeny && gates(event) && event != "beforeSubmitPrompt":
		out.Permission, out.UserMessage = "deny", r.Deny
		if event != "beforeReadFile" && event != "subagentStart" {
			out.AgentMessage = r.Deny
		}
	case ask == payload.AskContext && takesContext(event):
		out.Context = r.Context
	default:
		return nil, fmt.Errorf("%w: %s", payload.ErrNoChannel, event)
	}
	return json.Marshal(out)
}

// gates reports whether the hook's answer can stop what it is asked about.
func gates(event string) bool {
	switch event {
	case "beforeSubmitPrompt", "beforeReadFile", "beforeShellExecution", "beforeMCPExecution", "preToolUse", "subagentStart":
		return true
	}
	return false
}

// takesContext reports whether the event's output has an additional_context.
// The prompt's has none: what a prompt should be told has to go out at the
// session's start or on the call before.
func takesContext(event string) bool {
	switch event {
	case "sessionStart", "postToolUse", "postToolUseFailure":
		return true
	}
	return false
}
