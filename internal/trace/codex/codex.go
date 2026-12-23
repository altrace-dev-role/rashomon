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

	"github.com/altrace-dev-role/rashomon/internal/linescan"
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

	// message.
	Role    string `json:"role"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`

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

// Read sends one rollout's steps to fn in the order the file records them and
// returns how many lines it stepped over for being longer than
// report.TranscriptMaxLine. A record that does not parse, and one that is
// neither the person's nor the agent's, is passed over. It fills no content
// field: a call's Command, Paths and Changes and an answer's Output stay empty.
func Read(r io.Reader, fn func(trace.Step)) (skipped int, err error) { return read(r, fn, false) }

// ReadContent is Read with the content fields filled.
func ReadContent(r io.Reader, fn func(trace.Step)) (skipped int, err error) {
	return read(r, fn, true)
}

func read(r io.Reader, fn func(trace.Step), content bool) (skipped int, err error) {
	rd := reader{fn: fn, content: content}
	sc := linescan.New(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Scan() {
		var rec record
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		var it detail
		if json.Unmarshal(rec.Payload, &it) != nil {
			continue
		}
		rd.record(rec, &it)
	}
	rd.release(false)
	return sc.Skipped(), sc.Err()
}

// reader is the state one rollout is read with.
type reader struct {
	fn      func(trace.Step)
	content bool
	// session and cwd hold for the records that follow the one that set
	// them. The file's first session is its own: a forked session's file goes
	// on to repeat its parent's.
	session, cwd string
	// held are the lines of a user message whose author the next record
	// decides, and heldText their words together.
	held     []trace.Step
	heldText string
}

func (rd *reader) record(rec record, it *detail) {
	if rec.Type == "event_msg" && it.Type == "user_message" {
		rd.release(it.Message == rd.heldText)
		return
	}
	rd.release(false)
	base := trace.Step{Session: rd.session, At: stamp(rec.Timestamp), Cwd: rd.cwd}
	switch rec.Type {
	case "session_meta":
		if rd.session == "" {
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
			for _, c := range it.Content {
				s := base
				s.Text = c.Text
				rd.emit(s, trace.Text)
			}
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
	for _, c := range it.Content {
		if c.Text == "" {
			continue
		}
		s := base
		s.Text = c.Text
		s.Markup = strings.HasPrefix(strings.TrimSpace(c.Text), "<")
		rd.held = append(rd.held, s)
		rd.heldText += c.Text
	}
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
	rd.held, rd.heldText = nil, ""
}

func (rd *reader) call(base trace.Step, id, name string, input json.RawMessage) {
	rd.emit(base, trace.Entry)
	base.Call = &trace.CallStep{ID: id, Tool: name, Class: ActClass(name), Input: input}
	if rd.content {
		Fill(base.Call)
	}
	rd.emit(base, trace.Call)
}

func (rd *reader) result(base trace.Step, it *detail) {
	rd.emit(base, trace.Entry)
	text := outputText(it.Output)
	v := Judge(text)
	if inner, _, ok := wrapped(text); ok {
		text = inner
	}
	r := &trace.ResultStep{CallID: it.CallID, Failed: v.Failed, Denied: v.Denied, Error: v.Error}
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

// outputText is an answer's text: a string, or a list of text blocks.
func outputText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil {
		return string(raw)
	}
	for _, b := range blocks {
		s += b.Text
	}
	return s
}

func stamp(ts string) time.Time {
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}
	}
	return at
}
