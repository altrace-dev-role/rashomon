package hook

import (
	"encoding/json"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// CallFacts is the landed call as a lesson's trigger reads it (learning PR
// 7): what the command needs to make the agent-neutral event the learner
// matches, and the session, prompt and seq the finding is filed under. The
// hook reads no lesson and links no learner; cmd does, with these.
type CallFacts struct {
	Session, AgentID string
	// Event is PostToolUse, or FailureEvent.
	Event string
	Tool  string
	Input json.RawMessage
	Cwd   string
	// Seq is the seq the execution landed at.
	Seq int64
	// Failed is a failure event; Interrupted says the person stopped the
	// call, which is theirs and not the act's failure. ErrorHead is the
	// failure's error text (its first errorHeadBytes), "" for a success.
	Failed, Interrupted bool
	ErrorHead           string
}

// Call is the call this post landed, false when nothing landed at a seq
// (the record spilled, or the payload named no session). It evaluates and
// reads nothing: every field was taken at capture.
func (p *Post) Call() (CallFacts, bool) {
	if p.landedSeq <= 0 || p.toolName == "" {
		return CallFacts{}, false
	}
	if p.event != FailureEvent && p.event != string(steer.EventPostToolUse) {
		return CallFacts{}, false
	}
	return CallFacts{Session: p.sessionID, AgentID: p.agentID, Event: p.event, Tool: p.toolName, Input: p.toolInput,
		Cwd: p.cwd, Seq: p.landedSeq, Failed: p.event == FailureEvent, Interrupted: p.interrupted, ErrorHead: p.errHead}, true
}
