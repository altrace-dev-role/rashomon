package recap

import (
	"sync"

	"github.com/altrace-dev-role/rashomon/internal/jsonscan"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/steer/pattern"
)

// The notes delivered to the agent and the words the clause names them
// by, moved here from value.go unchanged (Law 10): each pattern's title,
// each event's <when>, and the reading of a prompt's delivered notes from
// a run's steer lines. TestFUN15b scans this file as it scans value.go.

// titles names each pattern a delivered note can carry in the clause (tech
// 2.2.11 Titles). integrity and model-switch are never delivered, and
// sequence-risk is reserved; none has a title. learned-fact reads "lesson",
// the word the learn verb and the consent screen use, where tech 2.2.11
// reads "known fix" (FD-10, signed by the owner 10-29, D175).
func titles() map[string]string {
	titlesOnce.Do(func() {
		titlesOnce.v = map[string]string{
			string(pattern.SubtaskGate):        "task check",
			string(pattern.RegressionLocation): "regression location",
			string(pattern.ContinuityBriefing): "briefing",
			string(pattern.TaskPreflight):      "project note",
			string(pattern.DeclaredFact):       "known fix",
			string(pattern.LearnedFact):        "lesson",
			string(pattern.PlatformRule):       "platform rule",
			string(pattern.IdenticalRetry):     "repeat-call note",
			string(pattern.CredSpray):          "credentials note",
			string(pattern.OrderingRule):       "ordering rule",
			string(pattern.AgentInterference):  "interference note",
			string(pattern.SubagentClaim):      "subagent check",
			string(pattern.ClaimVsRecord):      "record check",
			string(pattern.MaskedStatus):       "hidden-status note",
			string(pattern.StaleEvidence):      "stale-check note",
			string(pattern.BlastRadius):        "callers note",
			string(pattern.PlanCheck):          "plan check",
		}
	})
	return titlesOnce.v
}

// titlesOnce holds what titles returns, built on its first call and never at
// init (RES-2).
var titlesOnce struct {
	sync.Once
	v map[string]string
}

// whens is the clause's <when> by the delivering line's event (D78, D87):
// v0 delivers a PostToolUse note at PostToolUse itself (D54), so both
// PostToolUse and PostToolBatch read "after the call". SessionStart's
// compact and resume kinds are on no line, and the commit, push, pull-request
// and task phrases have no event, so those events render no <when>.
func whens() map[string]string {
	whensOnce.Do(func() {
		whensOnce.v = map[string]string{
			string(steer.EventPostToolUseFailure): "at the failure",
			string(steer.EventUserPromptSubmit):   "with your prompt",
			string(steer.EventSubagentStart):      "at the subagent start",
			string(steer.EventPostToolUse):        "after the call",
			string(steer.EventPostToolBatch):      "after the call",
		}
	})
	return whensOnce.v
}

// whensOnce holds what whens returns, built on its first call and never at
// init (RES-2).
var whensOnce struct {
	sync.Once
	v map[string]string
}

// Note is one note delivered to the agent in the prompt: its pattern, the
// event that delivered it, and the text the model received.
type Note struct {
	Pattern   string
	Event     string
	ModelText []byte
}

// noteKeys is the one KeySet a steer line is read with (RES-5's pattern: no
// decode of a whole line).
func noteKeys() *jsonscan.KeySet {
	noteKeysOnce.Do(func() {
		noteKeysOnce.v = jsonscan.NewKeySet("state", "prompt_id", "event", "pattern", "model_text")
	})
	return noteKeysOnce.v
}

// noteKeysOnce holds what noteKeys returns, built on its first call and never
// at init (RES-2).
var noteKeysOnce struct {
	sync.Once
	v *jsonscan.KeySet
}

const (
	nkState = iota
	nkPrompt
	nkEvent
	nkPattern
	nkModelText
	nkCount
)

// DeliveredNotes is the prompt's delivered notes among a run's steer lines:
// state delivered, prompt_id the prompt's, and a model text, which a flag
// lacks. A line that does not read is passed over; no prompt, no note.
func DeliveredNotes(lines [][]byte, promptID string) []Note {
	if promptID == "" {
		return nil
	}
	var notes []Note
	var out [nkCount]jsonscan.Span
	for _, b := range lines {
		if jsonscan.Top(b, noteKeys(), out[:]) != nil {
			continue
		}
		if text(b, out[nkState]) != string(steer.LineStateDelivered) || text(b, out[nkPrompt]) != promptID {
			continue
		}
		model := text(b, out[nkModelText])
		if model == "" {
			continue
		}
		notes = append(notes, Note{Pattern: text(b, out[nkPattern]), Event: text(b, out[nkEvent]), ModelText: []byte(model)})
	}
	return notes
}

// text is a string value's text, "" for any other kind or a bad escape.
func text(b []byte, sp jsonscan.Span) string {
	if sp.Kind != jsonscan.String {
		return ""
	}
	s, err := jsonscan.DecodeString(b, sp)
	if err != nil {
		return ""
	}
	return s
}
