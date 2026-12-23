// Package claudecode reads Claude Code's JSONL transcripts as trace steps. It
// is the one place Claude Code's transcript words are known: its record
// fields, its tool names, the openings of its tool errors, its denial kinds
// and the markers it writes in the person's slot.
package claudecode

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// line is the part of a transcript record the reader decodes.
type line struct {
	Type        string `json:"type"`
	SessionID   string `json:"sessionId"`
	IsSidechain bool   `json:"isSidechain"`
	IsMeta      bool   `json:"isMeta"`
	Timestamp   string `json:"timestamp"`
	Cwd         string `json:"cwd"`
	// DenialKind is Claude Code's own word for a refused call (2.1.280):
	// "user-rejected" when the person said no at the prompt,
	// "permission-rule" when a hook or a settings rule refused it. A record
	// without it is read from the result's text (report.UserRejected).
	DenialKind string `json:"toolDenialKind"`
	// Permission is who decided the call. Claude Code writes "user-rejected"
	// for some refusals no person made; the source then names another than
	// "user", such as "config". A record without it is the person's.
	Permission struct {
		Source string `json:"source"`
	} `json:"permissionDecision"`
	// Origin marks who wrote a user record (originKind). Versions before
	// the field write none.
	Origin origin `json:"origin"`
	// IsCompactSummary marks the summary Claude Code writes in the
	// person's slot when it compacts the conversation.
	IsCompactSummary bool `json:"isCompactSummary"`
	// Attachment is an attachment record's body. A prompt the person types
	// while the agent is working is one, of type queued_command, and for
	// most such prompts it is the only record that holds their words. Its
	// prompt is a string, or a list of blocks when an image was pasted.
	Attachment struct {
		Type      string          `json:"type"`
		Prompt    json.RawMessage `json:"prompt"`
		IsMeta    bool            `json:"isMeta"`
		HumanTurn bool            `json:"humanTurn"`
		// CommandMode is "task-notification" for a task's notice, at every
		// version, including those that write no origin mark on it.
		CommandMode string `json:"commandMode"`
		Origin      origin `json:"origin"`
	} `json:"attachment"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type origin struct {
	Kind string `json:"kind"`
}

type block struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
	Text      string          `json:"text"`
}

// Read sends one transcript's steps to fn in the order the file records them
// and returns how many records it stepped over for being longer than
// report.TranscriptMaxLine; a caller that must not lose a prompt checks it. A
// record that does not parse is passed over, and so are Claude Code's own
// context records (isMeta) and every record that is neither the person's
// nor the agent's, but for a prompt queued while the agent worked, which is
// one Said step with Queued set and no Entry of its own.
// It fills no content field: a call's Command, Paths and Changes and a
// result's Output stay empty.
func Read(r io.Reader, fn func(trace.Step)) (skipped int, err error) {
	return read(r, fn, false)
}

// ReadContent is Read with the content fields filled: each call's command,
// paths and changes, and each result's output.
func ReadContent(r io.Reader, fn func(trace.Step)) (skipped int, err error) {
	return read(r, fn, true)
}

func read(r io.Reader, fn func(trace.Step), content bool) (skipped int, err error) {
	sc := linescan.New(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Scan() {
		b := sc.Bytes()
		// Only user and assistant records, and the attachments that hold a
		// queued prompt, carry steps; progress, snapshot and summary records,
		// most of a transcript's bytes, are passed over before any decode.
		if !bytes.Contains(b, []byte(`"type":"user"`)) && !bytes.Contains(b, []byte(`"type":"assistant"`)) &&
			!bytes.Contains(b, []byte(`"queued_command"`)) {
			continue
		}
		var l line
		if json.Unmarshal(b, &l) != nil {
			continue
		}
		base := trace.Step{Session: l.SessionID, At: stamp(l.Timestamp), Cwd: l.Cwd, Sidechain: l.IsSidechain}
		switch l.Type {
		case "assistant":
			fn(entry(base))
			assistant(&l, base, fn, content)
		case "user":
			fn(entry(base))
			user(&l, base, fn, content)
		case "attachment":
			if a := &l.Attachment; a.Type == "queued_command" && !a.IsMeta {
				queued(&l, base, fn)
			}
		}
	}
	return sc.Skipped(), sc.Err()
}

func entry(base trace.Step) trace.Step {
	base.Kind = trace.Entry
	return base
}

func stamp(ts string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}
	}
	return at
}

func assistant(l *line, base trace.Step, fn func(trace.Step), content bool) {
	var blocks []block
	if json.Unmarshal(l.Message.Content, &blocks) != nil {
		return
	}
	s := base
	s.Kind = trace.Message
	fn(s)
	for i := range blocks {
		b := &blocks[i]
		switch b.Type {
		case "tool_use":
			s := base
			s.Kind = trace.Call
			s.Call = &trace.CallStep{ID: b.ID, Tool: b.Name, Class: ActClass(b.Name), Input: b.Input}
			if content {
				fill(s.Call)
			}
			fn(s)
		case "text":
			s := base
			s.Kind, s.Text = trace.Text, b.Text
			fn(s)
		}
	}
}

func user(l *line, base trace.Step, fn func(trace.Step), content bool) {
	if l.IsMeta {
		return
	}
	c := bytes.TrimSpace(l.Message.Content)
	if len(c) > 0 && c[0] == '"' {
		var s string
		if json.Unmarshal(c, &s) == nil {
			fn(said(l, base, s))
		}
		return
	}
	var blocks []block
	if json.Unmarshal(c, &blocks) != nil {
		return
	}
	for i := range blocks {
		if blocks[i].Type == "tool_result" {
			fn(result(l, base, &blocks[i], content))
		}
	}
	for i := range blocks {
		if blocks[i].Type == "text" {
			fn(said(l, base, blocks[i].Text))
		}
	}
}

// interruptMark is the line Claude Code writes when the person stops the
// agent mid-turn; a line that opens like it and says more ("... for tool
// use") follows the person refusing a call.
const interruptMark = "[Request interrupted by user]"

// said is a line in the person's slot. Its origin is the record's mark when
// it has one; Claude Code's compaction summary is the machine's; a record
// with no mark is the machine's when its text opens with Claude Code's
// markup, and unknown otherwise. Markup says whether the text opens with that
// markup, whatever the mark: a prompt the person typed can open with a paste.
func said(l *line, base trace.Step, text string) trace.Step {
	s := base
	s.Kind, s.Text = trace.Said, text
	t := strings.TrimSpace(text)
	s.Markup = strings.HasPrefix(t, "<")
	switch {
	case l.IsCompactSummary:
		s.Origin = trace.OriginMachine
	case l.Origin.Kind != "":
		s.Origin = originKind(l.Origin.Kind)
	case s.Markup:
		s.Origin = trace.OriginMachine
	}
	switch {
	case t == interruptMark:
		s.Signal = trace.SignalInterrupt
	case strings.HasPrefix(t, "[Request interrupted"):
		s.Signal = trace.SignalInterruptForTool
	}
	return s
}

// queued is a prompt the person typed while the agent was working, read from
// its attachment record: the person's when the record marks it as typed.
func queued(l *line, base trace.Step, fn func(trace.Step)) {
	a := &l.Attachment
	base.Kind, base.Queued = trace.Said, true
	switch {
	case a.Origin.Kind != "":
		base.Origin = originKind(a.Origin.Kind)
	case a.CommandMode == "task-notification":
		base.Origin = trace.OriginMachine
	case a.HumanTurn:
		base.Origin = trace.OriginPerson
	}
	emit := func(text string) {
		s := base
		s.Text = text
		s.Markup = strings.HasPrefix(strings.TrimSpace(text), "<")
		fn(s)
	}
	p := bytes.TrimSpace(a.Prompt)
	if len(p) > 0 && p[0] == '"' {
		var text string
		if json.Unmarshal(p, &text) == nil {
			emit(text)
		}
		return
	}
	var blocks []block
	if json.Unmarshal(p, &blocks) != nil {
		return
	}
	for i := range blocks {
		if blocks[i].Type == "text" {
			emit(blocks[i].Text)
		}
	}
}

// originKind maps Claude Code's origin kinds: "human" is the person;
// "peer" (another session) and "coordinator" (the agent that started a
// subagent) are a peer; "task-notification" and "auto-continuation" are the
// client's own lines; a kind this reader does not know is unknown.
func originKind(kind string) trace.Origin {
	switch kind {
	case "human":
		return trace.OriginPerson
	case "peer", "coordinator":
		return trace.OriginPeer
	case "task-notification", "auto-continuation":
		return trace.OriginMachine
	}
	return trace.OriginUnknown
}

func result(l *line, base trace.Step, b *block, content bool) trace.Step {
	s := base
	s.Kind = trace.Result
	r := &trace.ResultStep{CallID: b.ToolUseID, Failed: b.IsError}
	s.Result = r
	if content {
		r.Output, _, _ = report.ResultClass(b.IsError, b.Content)
	}
	if !b.IsError {
		return s
	}
	switch l.DenialKind {
	case "user-rejected":
		r.Denied = trace.DeniedByPerson
		if l.Permission.Source != "" && l.Permission.Source != "user" {
			r.Denied = trace.DeniedByRule
		}
		return s
	case "permission-rule":
		r.Denied = trace.DeniedByRule
		return s
	case "":
		// A version before the field: the text says which, below.
	default:
		r.Denied = trace.DeniedUnrecognised
		return s
	}
	text, denied, _ := report.ResultClass(true, b.Content)
	r.Text = text
	switch {
	case denied && report.UserRejected(text):
		r.Denied = trace.DeniedByPerson
	case denied:
		r.Denied = trace.DeniedOther
	default:
		r.Error = ToolError(text)
	}
	return s
}

// ActClass is the class of a call by Claude Code's tool name: its built-in
// tools by name, an MCP tool by its prefix, anything else trace.ActOther. A
// switch, not a map: a package-level map is built at process init, which
// every hook process pays (RES-2's init budget).
func ActClass(name string) trace.ActClass {
	if strings.HasPrefix(name, "mcp__") {
		return trace.ActExternal
	}
	switch name {
	case "Bash":
		return trace.ActExec
	case "BashOutput", "KillShell":
		return trace.ActExecControl
	case "Edit", "MultiEdit", "NotebookEdit":
		return trace.ActEdit
	case "Write":
		return trace.ActWrite
	case "Read", "NotebookRead":
		return trace.ActRead
	case "Glob", "Grep":
		return trace.ActSearch
	case "WebFetch", "WebSearch":
		return trace.ActFetch
	case "Task", "Agent":
		return trace.ActDelegate
	case "ExitPlanMode":
		return trace.ActPlan
	case "AskUserQuestion":
		return trace.ActAsk
	}
	return trace.ActOther
}

// ToolError is the kind of tool error by the opening Claude Code writes for
// it, those measured on real transcripts (SEED1 approach note). A command's
// own failure (Exit code N) is not one.
func ToolError(text string) trace.ToolError {
	t := strings.TrimPrefix(text, "<tool_use_error>")
	if len(t) > 160 {
		t = t[:160]
	}
	switch {
	case strings.HasPrefix(t, "String to replace not found in file"):
		return trace.ErrorEditNotFound
	case strings.HasPrefix(t, "Found ") && strings.Contains(t, " matches of the string to replace"):
		return trace.ErrorEditAmbiguous
	case strings.HasPrefix(t, "No changes to make: old_string and new_string are exactly the same"):
		return trace.ErrorEditNoChange
	case strings.HasPrefix(t, "File has been modified since read"):
		return trace.ErrorStaleWrite
	case strings.HasPrefix(t, "File has not been read yet"):
		return trace.ErrorUnreadWrite
	case strings.HasPrefix(t, "File content (") && strings.Contains(t, "exceeds maximum"):
		return trace.ErrorTooLarge
	case strings.HasPrefix(t, "File does not exist"):
		return trace.ErrorNoSuchFile
	case strings.HasPrefix(t, "InputValidationError: "):
		return trace.ErrorBadInput
	}
	return trace.ErrorNone
}
