package gemini

import (
	"encoding/json"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/events/payload"
)

type message struct {
	Text string `json:"systemMessage"`
}

type step struct {
	Message message `json:"systemMessage"`
}

type output struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Inject   []step `json:"injectSteps,omitempty"`
}

// Render is the JSON the agent reads for a reply on an event; it drops an answer
// with a key it does not know. With nothing to say that is an empty object, but
// for PreToolUse, where it is no bytes: a decision left out there is taken as
// allow, which runs the tool without asking the person. A reply the event has no
// channel for is payload.ErrNoChannel.
func Render(event string, r payload.Reply) ([]byte, error) {
	ask, err := r.Ask()
	if err != nil {
		return nil, err
	}
	var out output
	switch {
	case ask == payload.AskNothing:
		if event == "PreToolUse" {
			return nil, nil
		}
	case ask == payload.AskContinue && event == "Stop":
		out = output{Decision: "continue", Reason: r.Continue}
	case ask == payload.AskDeny && event == "PreToolUse":
		out = output{Decision: "deny", Reason: r.Deny}
	case ask == payload.AskContext && (event == "SessionStart" || event == "PreInvocation"):
		out.Inject = []step{{Message: message{Text: r.Context}}}
	default:
		return nil, fmt.Errorf("%w: %s", payload.ErrNoChannel, event)
	}
	return json.Marshal(out)
}
