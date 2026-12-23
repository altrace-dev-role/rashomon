package codex

import (
	"encoding/json"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/events/payload"
)

type specific struct {
	Event    string `json:"hookEventName"`
	Decision string `json:"permissionDecision,omitempty"`
	Reason   string `json:"permissionDecisionReason,omitempty"`
	Context  string `json:"additionalContext,omitempty"`
}

type output struct {
	Decision string    `json:"decision,omitempty"`
	Reason   string    `json:"reason,omitempty"`
	Specific *specific `json:"hookSpecificOutput,omitempty"`
}

// Render is the JSON Codex reads for a reply on an event, or no bytes when
// there is nothing to say: Codex takes an exit 0 with no output as success, and
// a hook that only watches must not print a decision to allow. A reply the event
// has no channel for is payload.ErrNoChannel.
func Render(event string, r payload.Reply) ([]byte, error) {
	ask, err := r.Ask()
	if err != nil {
		return nil, err
	}
	var out output
	switch {
	case ask == payload.AskNothing:
		return nil, nil
	case ask == payload.AskContinue && (event == "Stop" || event == "SubagentStop"):
		out = output{Decision: "block", Reason: r.Continue}
	case ask == payload.AskDeny && event == "PreToolUse":
		out.Specific = &specific{Event: event, Decision: "deny", Reason: r.Deny}
	case ask == payload.AskContext && takesContext(event):
		out.Specific = &specific{Event: event, Context: r.Context}
	default:
		return nil, fmt.Errorf("%w: %s", payload.ErrNoChannel, event)
	}
	return json.Marshal(out)
}

// takesContext reports whether the event's output has an additionalContext.
func takesContext(event string) bool {
	switch event {
	case "SessionStart", "SubagentStart", "UserPromptSubmit", "PreToolUse", "PostToolUse":
		return true
	}
	return false
}
