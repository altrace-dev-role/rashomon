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

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// line is the part of a transcript record the reader decodes.
type line struct {
	Type        string `json:"type"`
	SessionID   string `json:"sessionId"`
	IsSidechain mark   `json:"isSidechain"`
	IsMeta      mark   `json:"isMeta"`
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
	IsCompactSummary mark `json:"isCompactSummary"`
	// Attachment is an attachment record's body. A prompt the person types
	// while the agent is working is one, of type queued_command, and for
	// most such prompts it is the only record that holds their words. Its
	// prompt is a string, or a list of blocks when an image was pasted.
	Attachment struct {
		Type      string          `json:"type"`
		Prompt    json.RawMessage `json:"prompt"`
		IsMeta    mark            `json:"isMeta"`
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

// mark is a flag that says a record is not the person's own words. unread is one
// that is there and is neither true nor false, a shape this reader does not
// know: what stands in the person's slot beside it is kept and is not taken for
// the person's (line.unsure), and the record is counted.
type mark struct{ set, unread bool }

// UnmarshalJSON reads the flag and never fails.
func (m *mark) UnmarshalJSON(b []byte) error {
	v := string(b)
	*m = mark{set: v == "true", unread: v != "true" && v != "false" && v != "null"}
	return nil
}

// unsure says that whether the record is the person's cannot be read.
func (l *line) unsure() bool {
	return l.IsMeta.unread || l.IsSidechain.unread || l.IsCompactSummary.unread || l.Attachment.IsMeta.unread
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
// and returns how many records it did not read whole: those stepped over for
// being longer than report.TranscriptMaxLine, those that are no JSON
// (trace.Records), those whose message or whose content is of another type, or
// is not there, those with a flag that is neither true nor false (mark), and
// those read short for holding more than trace.MaxList blocks. A caller that
// must not lose a prompt checks it. A record with any other field of another
// type than this reader knows is read without that field. Passed over are Claude
// Code's own context records (isMeta) and every record that is neither the person's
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

// reader is the state one transcript is read with.
type reader struct {
	// calls is the class of each call read so far, by its id: a result names
	// its call and not the tool, and whether its text says how the call ended
	// depends on the tool.
	calls map[string]trace.ActClass
	// cut counts the records read short of their last block, or of all of
	// them, each once.
	cut int
}

func read(r io.Reader, fn func(trace.Step), content bool) (skipped int, err error) {
	rd := reader{calls: map[string]trace.ActClass{}}
	sc := trace.NewRecords(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Next() {
		b := sc.Bytes()
		// Only user and assistant records, and the attachments that hold a
		// queued prompt, carry steps; progress, snapshot and summary records,
		// most of a transcript's bytes, are passed over before any decode.
		if !bytes.Contains(b, []byte(`"type":"user"`)) && !bytes.Contains(b, []byte(`"type":"assistant"`)) &&
			!bytes.Contains(b, []byte(`"queued_command"`)) {
			sc.Pass()
			continue
		}
		var l line
		if !sc.Decode(&l) {
			continue
		}
		base := trace.Step{Session: l.SessionID, At: stamp(l.Timestamp), Cwd: l.Cwd, Sidechain: l.IsSidechain.set || l.IsSidechain.unread}
		was := rd.cut
		switch l.Type {
		case "assistant":
			fn(entry(base))
			rd.assistant(&l, base, fn, content)
		case "user":
			fn(entry(base))
			rd.user(&l, base, fn, content)
		case "attachment":
			if l.Attachment.Type != "queued_command" {
				continue
			}
			if !l.Attachment.IsMeta.set {
				rd.queued(&l, base, fn)
			}
		default:
			continue
		}
		if l.unsure() {
			rd.cut++
		}
		rd.cut = min(rd.cut, was+1)
	}
	return sc.Skipped() + rd.cut, sc.Err()
}

// blocks are the blocks of a content list, kept for a record whose blocks are
// not sent in the order written: a record's results go before its words. ok is
// false for content that is no list. No more than trace.MaxList are kept, and
// a list with more counts once in cut.
func (rd *reader) blocks(raw []byte) (blocks []block, ok bool) {
	list, ok := trace.List[block](raw)
	var b block
	for list.Next(&b) {
		blocks = append(blocks, b)
	}
	if list.Cut() {
		rd.cut++
	}
	return blocks, ok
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

// assistant sends a message of the agent's, a block at a time: its blocks are
// sent in the order written, so none is kept.
func (rd *reader) assistant(l *line, base trace.Step, fn func(trace.Step), content bool) {
	list, ok := trace.List[block](l.Message.Content)
	if !ok {
		rd.cut++
		return
	}
	s := base
	s.Kind = trace.Message
	fn(s)
	var b block
	for list.Next(&b) {
		switch b.Type {
		case "tool_use":
			s := base
			s.Kind = trace.Call
			s.Call = &trace.CallStep{ID: b.ID, Tool: b.Name, Class: ActClass(b.Name), Input: b.Input}
			if b.ID != "" { // one with no id is no answer's own call (W7C-Diff-1 #7)
				rd.calls[b.ID] = s.Call.Class
			}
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
	if list.Cut() {
		rd.cut++
	}
}

func (rd *reader) user(l *line, base trace.Step, fn func(trace.Step), content bool) {
	if l.IsMeta.set {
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
	blocks, ok := rd.blocks(c)
	if !ok {
		rd.cut++
		return
	}
	for i := range blocks {
		if blocks[i].Type == "tool_result" {
			fn(rd.result(l, base, &blocks[i], content))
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
// it has one; Claude Code's compaction summary is the machine's, and so is a
// record whose flags do not read (line.unsure); a record
// with no mark is the machine's when its text opens with Claude Code's
// markup, and unknown otherwise. Markup says whether the text opens with that
// markup, whatever the mark: a prompt the person typed can open with a paste.
func said(l *line, base trace.Step, text string) trace.Step {
	s := base
	s.Kind, s.Text = trace.Said, text
	t := strings.TrimSpace(text)
	s.Markup = strings.HasPrefix(t, "<")
	switch {
	case l.IsCompactSummary.set, l.unsure():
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
func (rd *reader) queued(l *line, base trace.Step, fn func(trace.Step)) {
	a := &l.Attachment
	base.Kind, base.Queued = trace.Said, true
	switch {
	case l.unsure():
		base.Origin = trace.OriginMachine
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
	blocks, ok := rd.blocks(p)
	if !ok {
		rd.cut++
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

// result is a tool's answer. Whether the call failed is the record's own word
// (is_error), and so is who refused it where the version writes that. Where it
// does not, the answer's text says, of a call this reader saw and classed as a
// command or a change to a file: Claude Code words those refusals itself. The
// failure of any other tool can be words from outside that open like a refusal
// nobody made, an external server's above all, and names no refusal. A tool
// error is read by its opening for every tool but an external one, whose
// errors are its server's own words.
func (rd *reader) result(l *line, base trace.Step, b *block, content bool) trace.Step {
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
	class, seen := rd.calls[b.ToolUseID]
	if !seen || !class.ExecOrEdit() {
		denied = false
	}
	switch {
	case denied && report.UserRejected(text):
		r.Denied = trace.DeniedByPerson
	case denied:
		r.Denied = trace.DeniedOther
	case class != trace.ActExternal:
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
	case "BashOutput", "KillShell", "TaskOutput", "TaskStop":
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
