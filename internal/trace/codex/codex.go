// Package codex reads the rollout files OpenAI's Codex CLI keeps of a session
// (~/.codex/sessions/<year>/<month>/<day>/rollout-*.jsonl) as trace steps. It is
// the one place Codex's tool names, its patch text and the words of its tool
// answers are known; internal/hookio/codex reads a hook's call through it, so a
// call says the same thing whichever of the two it was read from.
package codex

import (
	"encoding/json"
	"io"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// record is one line of a rollout.
type record struct {
	Timestamp string          `json:"timestamp"`
	Type      string          `json:"type"`
	Payload   json.RawMessage `json:"payload"`
}

// detail is the part of a record's payload the reader decodes, over every
// record type it reads.
type detail struct {
	Type string `json:"type"`

	// session_meta and turn_context.
	ID  string `json:"id"`
	Cwd string `json:"cwd"`

	// message. Content is a list of text blocks, read one at a time and
	// never decoded whole (trace.List).
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`

	// The calls and their answers. Arguments is a function call's JSON in a
	// string, Input a custom tool's own text, Output a string or a list of
	// text blocks.
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
	Input     json.RawMessage `json:"input"`
	CallID    string          `json:"call_id"`
	Output    json.RawMessage `json:"output"`
	Action    json.RawMessage `json:"action"`

	// event_msg and compacted.
	Message string `json:"message"`
	Reason  string `json:"reason"`
}

// textBlock is one block of a message's content or of an answer's output.
type textBlock struct {
	Text string `json:"text"`
}

// Read sends one rollout's steps to fn in the order the file records them and
// returns how many lines it did not read whole: those stepped over for being
// longer than report.TranscriptMaxLine, those that are no JSON (trace.Records),
// those whose payload or list of blocks is of another type, and those read short
// for holding more than trace.MaxList blocks. A record that is neither the
// person's nor the agent's is passed over. It fills no content
// field: a call's Command, Paths and Changes and an answer's Output stay empty.
func Read(r io.Reader, fn func(trace.Step)) (skipped int, err error) { return read(r, fn, false) }

// ReadContent is Read with the content fields filled.
func ReadContent(r io.Reader, fn func(trace.Step)) (skipped int, err error) {
	return read(r, fn, true)
}

func read(r io.Reader, fn func(trace.Step), content bool) (skipped int, err error) {
	rd := reader{fn: fn, content: content, calls: map[string]made{}}
	sc := trace.NewRecords(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Next() {
		var rec record
		if !sc.Decode(&rec) || len(rec.Payload) == 0 {
			continue
		}
		var it detail
		if p := rec.Payload[0]; p != '{' && p != 'n' { // no object and no null: nothing of it can be read
			rd.cut++
			continue
		}
		if trace.Lenient(rec.Payload, &it); !trace.ListOrNone(it.Content) {
			rd.cut++
		}
		rd.record(rec, &it)
	}
	rd.release(false)
	return sc.Skipped() + rd.cut, sc.Err()
}

// reader is the state one rollout is read with.
type reader struct {
	fn      func(trace.Step)
	content bool
	// session and cwd hold for the records that follow the one that set
	// them. The file's first session record is its own, whether or not it
	// names a session: a forked session's file goes on to repeat its parent's.
	session, cwd string
	seenMeta     bool
	// held are the lines of a user message whose author the next record
	// decides, and heldText their words together.
	held     []trace.Step
	heldText strings.Builder
	// calls is what is kept of each call read so far, by its id: an answer
	// names its call and not the tool, and only some tools' answers are
	// Codex's own words.
	calls map[string]made
	// cut counts the records read short of their last block, or of all of them.
	cut int
}

// made is a call whose answer may come: its class, and for a command the input
// that holds it, which an answer that quotes it is read by (reason).
type made struct {
	class trace.ActClass
	input json.RawMessage
}

// command is the command the call ran, "" for a call of another class. It is
// read only for a call that was not carried out.
func (c made) command() string {
	s := trace.CallStep{Class: c.class, Input: c.input}
	if c.class == trace.ActExec {
		Fill(&s)
	}
	return s.Command
}

func (rd *reader) record(rec record, it *detail) {
	if rec.Type == "event_msg" && it.Type == "user_message" {
		rd.release(it.Message == rd.heldText.String())
		return
	}
	rd.release(false)
	base := trace.Step{Session: rd.session, At: stamp(rec.Timestamp), Cwd: rd.cwd}
	switch rec.Type {
	case "session_meta":
		if !rd.seenMeta {
			rd.seenMeta = true
			rd.session, rd.cwd = it.ID, it.Cwd
		}
	case "turn_context":
		if it.Cwd != "" {
			rd.cwd = it.Cwd
		}
	case "response_item":
		rd.response(base, it)
	case "compacted":
		if it.Message != "" {
			rd.said(base, it.Message, trace.OriginMachine, trace.SignalNone)
		}
	case "event_msg":
		// The line Codex also writes in the person's slot does not say why
		// the turn ended; this record does, so the signal is read here once.
		if it.Type == "turn_aborted" && it.Reason == "interrupted" {
			rd.said(base, "", trace.OriginMachine, trace.SignalInterrupt)
		}
	}
}

func (rd *reader) response(base trace.Step, it *detail) {
	switch it.Type {
	case "message":
		switch it.Role {
		case "user":
			rd.hold(base, it)
		case "assistant":
			rd.emit(base, trace.Entry)
			rd.emit(base, trace.Message)
			list, _ := trace.List[textBlock](it.Content)
			var c textBlock
			for list.Next(&c) {
				s := base
				s.Text = c.Text
				rd.emit(s, trace.Text)
			}
			rd.ended(&list)
		}
	case "function_call":
		rd.call(base, it.CallID, it.Name, arguments(it.Arguments))
	case "custom_tool_call":
		rd.call(base, it.CallID, it.Name, it.Input)
	case "web_search_call":
		rd.call(base, "", webSearch, it.Action)
	case "function_call_output", "custom_tool_call_output":
		rd.result(base, it)
	}
}

func (rd *reader) emit(s trace.Step, k trace.Kind) {
	s.Kind = k
	rd.fn(s)
}

// ended counts a list that was read short of its last block.
func (rd *reader) ended(list *trace.Elements[textBlock]) {
	if list.Cut() {
		rd.cut++
	}
}

// said sends a line the client wrote.
func (rd *reader) said(base trace.Step, text string, by trace.Origin, sig trace.Signal) {
	rd.emit(base, trace.Entry)
	base.Text, base.Origin, base.Signal = text, by, sig
	rd.emit(base, trace.Said)
}

// hold keeps a user message until the next record says whether the person typed
// it: Codex writes its own context in the same slot, and records a typed prompt
// a second time, as an event, on the line that follows the message.
func (rd *reader) hold(base trace.Step, it *detail) {
	list, _ := trace.List[textBlock](it.Content)
	var c textBlock
	for list.Next(&c) {
		if c.Text == "" {
			continue
		}
		s := base
		s.Text = c.Text
		s.Markup = strings.HasPrefix(strings.TrimSpace(c.Text), "<")
		rd.held = append(rd.held, s)
		rd.heldText.WriteString(c.Text)
	}
	rd.ended(&list)
}

// release sends the held lines: the person's when typed, the client's when they
// open like its context blocks, and of unknown origin otherwise.
func (rd *reader) release(typed bool) {
	if len(rd.held) == 0 {
		return
	}
	entry := rd.held[0]
	entry.Text, entry.Markup = "", false
	rd.emit(entry, trace.Entry)
	for _, s := range rd.held {
		switch {
		case typed:
			s.Origin = trace.OriginPerson
		case s.Markup || strings.HasPrefix(s.Text, "# AGENTS.md"):
			s.Origin = trace.OriginMachine
		}
		rd.emit(s, trace.Said)
	}
	rd.held = nil
	rd.heldText.Reset()
}

func (rd *reader) call(base trace.Step, id, name string, input json.RawMessage) {
	rd.emit(base, trace.Entry)
	base.Call = &trace.CallStep{ID: id, Tool: name, Class: ActClass(name), Input: input}
	if id != "" { // a search has none, and would be every answer's with none (W7C-Diff-1 #7)
		c := made{class: base.Call.Class}
		if c.class == trace.ActExec {
			c.input = input
		}
		rd.calls[id] = c
	}
	if rd.content {
		Fill(base.Call)
	}
	rd.emit(base, trace.Call)
}

// result sends an answer. Its text is read for a verdict only when it answers
// a call this reader saw and classed as a command or a change to a file: Codex
// words those answers itself. Any other tool's answer is words from outside, a
// file's or an external server's, that can open like a header or a refusal of
// Codex's, so it is kept as it is and says nothing of how the call ended.
func (rd *reader) result(base trace.Step, it *detail) {
	rd.emit(base, trace.Entry)
	text := rd.outputText(it.Output)
	var v Verdict
	if c, seen := rd.calls[it.CallID]; seen && c.class.ExecOrEdit() {
		command := ""
		if strings.HasPrefix(text, "exec_command failed for `") {
			command = c.command()
		}
		v = judge(command, text)
		if inner, _, ok := wrapped(text); ok {
			text = inner
		}
	}
	r := &trace.ResultStep{CallID: it.CallID, Failed: v.Failed, Running: v.Running, Denied: v.Denied, Error: v.Error}
	if v.Failed {
		r.Text = text
	}
	if rd.content {
		r.Output = text
	}
	base.Result = r
	rd.emit(base, trace.Result)
}

// arguments is a function call's input: the JSON inside the string Codex keeps
// it in, or the string itself when what is inside is not JSON.
func arguments(raw json.RawMessage) json.RawMessage {
	var s string
	if json.Unmarshal(raw, &s) == nil && json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	return raw
}

// outputText is an answer's text: a string, or a list of text blocks, joined
// in one buffer so that a list of many is not copied once for each.
func (rd *reader) outputText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	list, ok := trace.List[textBlock](raw)
	if !ok {
		return string(raw)
	}
	var text strings.Builder
	var b textBlock
	for list.Next(&b) {
		text.WriteString(b.Text)
	}
	rd.ended(&list)
	return text.String()
}

func stamp(ts string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}
	}
	return at
}
