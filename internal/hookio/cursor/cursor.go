// Package cursor reads and answers the hooks of the Cursor editor and its
// command line, and installs them. It is the one place Cursor's hook names and
// payload keys are known: Decode turns a payload into the canonical event
// (events.Event), Render turns a canonical reply into the JSON Cursor reads, and
// the installer writes the entries of ~/.cursor/hooks.json or a repository's
// .cursor/hooks.json.
//
// A hook that exits with status 2 blocks the act it was asked about. A program
// that runs this adapter must turn its own failures, a panic included, into an
// exit status of 0.
package cursor

import (
	"cmp"
	"encoding/json"
	"fmt"

	"github.com/altrace-dev-role/rashomon/internal/events"
	"github.com/altrace-dev-role/rashomon/internal/events/payload"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	tracecursor "github.com/altrace-dev-role/rashomon/internal/trace/cursor"
)

// Name is the agent's name, in the installed command and on its events.
const Name = "cursor"

// Events are the hooks this adapter reads. Cursor reports one call through
// several of them.
func Events() []string {
	return []string{"sessionStart", "sessionEnd", "beforeSubmitPrompt", "beforeReadFile", "beforeShellExecution",
		"beforeMCPExecution", "preToolUse", "afterFileEdit", "postToolUse", "postToolUseFailure",
		"preCompact", "subagentStart", "subagentStop", "stop"}
}

// Installed are the hooks an install writes, in order: those whose reply can
// carry what this program has to say. The hook of a prompt's text is not one,
// and the hook of a file edited takes no reply, so an edit is read from the
// generic hook that follows it.
func Installed() []string { return []string{"sessionStart", "postToolUse"} }

// EventKind maps a hook event and, for stop, the status it carries to the
// canonical kind and form. preCompact is the only word of a compaction Cursor
// gives, so it is the one a count reads. ok is false for an event this adapter
// does not map.
func EventKind(event, status string) (kind events.Kind, form string, ok bool) {
	switch event {
	case "sessionStart":
		return events.SessionStart, "", true
	case "sessionEnd":
		return events.SessionEnd, "", true
	case "beforeSubmitPrompt":
		return events.Prompt, "", true
	case "beforeReadFile", "beforeShellExecution", "beforeMCPExecution", "preToolUse":
		return events.ActDeclared, "", true
	case "afterFileEdit", "postToolUse":
		return events.ActLanded, "", true
	case "postToolUseFailure":
		return events.ActFailed, "", true
	case "preCompact":
		return events.Boundary, events.Compact, true
	case "subagentStart":
		return events.Boundary, events.SubagentStart, true
	case "subagentStop":
		return events.Boundary, events.SubagentStop, true
	case "stop":
		if status == "error" {
			return events.StopFailed, "", true
		}
		return events.Stop, "", true
	}
	return "", "", false
}

// native is the part of a Cursor hook payload the adapter reads. The person's
// address and the content of a file about to be read are in the payload too,
// and are left there.
type native struct {
	Event           string   `json:"hook_event_name"`
	Conversation    string   `json:"conversation_id"`
	Parent          string   `json:"parent_conversation_id"`
	Generation      string   `json:"generation_id"`
	Model           string   `json:"model"`
	Version         string   `json:"cursor_version"`
	Roots           []string `json:"workspace_roots"`
	Cwd             string   `json:"cwd"`
	Transcript      string   `json:"transcript_path"`
	AgentTranscript string   `json:"agent_transcript_path"`

	Prompt    string  `json:"prompt"`
	Reason    string  `json:"reason"`
	Trigger   string  `json:"trigger"`
	Status    string  `json:"status"`
	LoopCount float64 `json:"loop_count"`
	Subagent  string  `json:"subagent_id"`
	Summary   string  `json:"summary"`

	Command    string          `json:"command"`
	FilePath   string          `json:"file_path"`
	Edits      json.RawMessage `json:"edits"` // a list of edit, read one at a time (trace.List)
	ToolName   string          `json:"tool_name"`
	ToolUseID  string          `json:"tool_use_id"`
	ToolInput  json.RawMessage `json:"tool_input"`
	ToolOutput string          `json:"tool_output"`

	ErrorMessage string `json:"error_message"`
	FailureType  string `json:"failure_type"`
}

type edit struct {
	Old string `json:"old_string"`
	New string `json:"new_string"`
}

// Decode reads one hook payload into its canonical event. event is the one the
// installed command names; "" takes the payload's own word. ok is false, with no
// error, for an event this adapter does not map. A landed act whose result says
// it failed is a failed act. The event's seq, time and repository are the
// recorder's to set.
func Decode(event string, raw []byte) (e events.Event, ok bool, err error) {
	var in native
	if err := json.Unmarshal(raw, &in); err != nil {
		return events.Event{}, false, fmt.Errorf("%w: %v", payload.ErrHook, err)
	}
	if event, err = payload.EventName(event, in.Event); err != nil {
		return events.Event{}, false, err
	}
	kind, form, ok := EventKind(event, in.Status)
	if !ok {
		return events.Event{}, false, nil
	}
	session := in.Conversation
	if in.Parent != "" {
		session = in.Parent
	}
	if session == "" {
		return events.Event{}, false, fmt.Errorf("%w: %s names no conversation", payload.ErrHook, event)
	}
	b := body(event, &in)
	if b.Result != nil {
		kind = b.Result.Kind()
	}
	e, err = payload.Event(events.Agent{Name: Name, Version: in.Version}, kind, form, session, b)
	return e, err == nil, err
}

func body(event string, in *native) payload.Body {
	b := payload.Body{Cwd: in.Cwd, Transcript: in.Transcript, Model: in.Model, Turn: in.Generation}
	if b.Cwd == "" && len(in.Roots) == 1 {
		b.Cwd = in.Roots[0]
	}
	switch event {
	case "sessionStart":
	case "beforeSubmitPrompt":
		b.Prompt = in.Prompt
	case "sessionEnd":
		b.Reason = in.Reason
	case "stop":
		b.Reason, b.Continued = in.Status, in.LoopCount > 0
	case "preCompact":
		b.Reason = in.Trigger
	case "subagentStart":
		b.Subagent = in.Subagent
	case "subagentStop":
		b.Subagent, b.Reason, b.Message, b.Continued = in.Subagent, in.Status, in.Summary, in.LoopCount > 0
		if in.AgentTranscript != "" {
			b.Transcript = in.AgentTranscript
		}
	default:
		b.Call, b.Result = act(event, in)
	}
	// A subagent's hook names its parent's conversation, and that is the
	// session its event is filed under. Its own id, or its own conversation
	// where the hook gives no id, is what keeps the event from reading as the
	// parent's own.
	if in.Parent != "" {
		own := in.Conversation
		if own == in.Parent {
			own = ""
		}
		b.Subagent = cmp.Or(in.Subagent, own)
	}
	return b
}

// named is the one file a hook names, and none when it names none: a path of
// no words is no path.
func named(path string) []string {
	if path == "" {
		return nil
	}
	return []string{path}
}

// act is the call an act's hook is about and, once it ended, what it came to.
func act(event string, in *native) (*payload.Call, *payload.Result) {
	switch event {
	case "beforeReadFile":
		return call(&trace.CallStep{Tool: "Read", Paths: named(in.FilePath)}), nil
	case "beforeShellExecution":
		c := call(&trace.CallStep{Tool: "Shell", Command: in.Command})
		c.Dir = in.Cwd
		return c, nil
	case "beforeMCPExecution":
		return call(&trace.CallStep{Tool: tracecursor.ExternalPrefix + in.ToolName}), nil
	case "afterFileEdit":
		c := &trace.CallStep{Tool: "Write", Paths: named(in.FilePath)}
		if in.FilePath != "" { // a change to no file is no change the reader can place
			list, _ := trace.List[edit](in.Edits)
			var e edit
			for list.Next(&e) {
				c.Changes = append(c.Changes, trace.Change{Path: in.FilePath, Old: e.Old, New: e.New})
			}
		}
		out := call(c)
		// The hook has one name for a whole file written and a part of one
		// changed; it gives the parts, so it is read as an edit.
		out.Class = payload.ClassName(trace.ActEdit)
		return out, &payload.Result{Outcome: payload.Succeeded}
	}
	step := &trace.CallStep{ID: in.ToolUseID, Tool: in.ToolName, Class: tracecursor.ActClass(in.ToolName), Input: in.ToolInput}
	tracecursor.Fill(step)
	c := payload.FromStep(step)
	var dir struct {
		Dir string `json:"working_directory"`
	}
	if step.Class == trace.ActExec && json.Unmarshal(in.ToolInput, &dir) == nil {
		c.Dir = dir.Dir
	}
	switch event {
	case "postToolUse":
		return c, landed(step, in.ToolOutput)
	case "postToolUseFailure":
		return c, &payload.Result{CallID: step.ID, Outcome: payload.Failed, Error: in.ErrorMessage,
			Denied: in.FailureType == "permission_denied"}
	}
	return c, nil
}

func call(c *trace.CallStep) *payload.Call {
	c.Class = tracecursor.ActClass(c.Tool)
	return payload.FromStep(c)
}

// landed is what a postToolUse says of its call. Cursor sends it for a call that
// went well, and a command that ran and failed can count as one: its exit status
// is in the output and decides, and a command with none has no verdict.
func landed(c *trace.CallStep, output string) *payload.Result {
	r := &payload.Result{CallID: c.ID, Outcome: payload.Succeeded, Output: output}
	if c.Class != trace.ActExec {
		return r
	}
	r.Outcome = payload.Unknown
	var out struct {
		Exit   *int    `json:"exitCode"`
		Stdout *string `json:"stdout"`
		Stderr string  `json:"stderr"`
	}
	if json.Unmarshal([]byte(output), &out) != nil {
		return r
	}
	if out.Stdout != nil {
		r.Output = *out.Stdout + out.Stderr
	}
	if r.Exit = out.Exit; r.Exit != nil {
		r.Outcome = payload.Succeeded
		if *r.Exit != 0 {
			r.Outcome = payload.Failed
		}
	}
	return r
}
