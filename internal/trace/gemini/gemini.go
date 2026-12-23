// Package gemini reads the transcripts Google's Antigravity and its command line
// keep of a conversation (transcript_full.jsonl under ~/.gemini) as trace steps.
// It is the one place that agent's tool names, record types and the words of its
// answers are known; internal/hookio/gemini reads a hook's call through it.
//
// The file names no session and no directory, and gives a call no id: an answer
// is matched to its call by order.
package gemini

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// record is one line of a transcript.
type record struct {
	Step      int    `json:"step_index"`
	Source    string `json:"source"`
	Type      string `json:"type"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	Content   string `json:"content"`
	ExitCode  *int   `json:"exit_code"`
	ToolCalls []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"tool_calls"`
}

// Read sends one transcript's steps to fn in the order the file records them and
// returns how many lines it stepped over for being longer than
// report.TranscriptMaxLine. A line that does not parse, and a record that holds
// no words and no call, is passed over. It fills no content field: a call's
// Command, Paths and Changes and an answer's Output stay empty.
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
		if json.Unmarshal(sc.Bytes(), &rec) == nil {
			rd.record(&rec)
		}
	}
	return sc.Skipped(), sc.Err()
}

type reader struct {
	fn      func(trace.Step)
	content bool
	// waiting are the ids of the last response's calls with no answer yet, in
	// the order made. A response starts it again, so a call that never got an
	// answer costs its own and no later call's.
	waiting []string
}

func (rd *reader) record(rec *record) {
	at, err := time.Parse(time.RFC3339Nano, rec.CreatedAt)
	if err != nil {
		at = time.Time{}
	}
	base := trace.Step{At: at}
	switch {
	case rec.Source == "MODEL" && rec.Type == "PLANNER_RESPONSE":
		rd.response(base, rec)
	case rec.Source == "MODEL":
		rd.answer(base, rec)
	case rec.Content == "":
	case rec.Source == "USER_EXPLICIT":
		rd.said(base, request(rec.Content), trace.OriginPerson)
	default:
		// The client's own: a message to the model, or the summary it
		// carries on from after a compaction.
		rd.said(base, rec.Content, trace.OriginMachine)
	}
}

func (rd *reader) emit(s trace.Step, k trace.Kind) {
	s.Kind = k
	rd.fn(s)
}

func (rd *reader) said(base trace.Step, text string, by trace.Origin) {
	rd.emit(base, trace.Entry)
	base.Text, base.Origin = text, by
	base.Markup = strings.HasPrefix(strings.TrimSpace(text), "<")
	rd.emit(base, trace.Said)
}

// request is what the person typed: the words inside the mark the client puts
// around them, without the context it adds after.
func request(content string) string {
	const open, shut = "<USER_REQUEST>", "</USER_REQUEST>"
	body, ok := strings.CutPrefix(strings.TrimSpace(content), open)
	if !ok {
		return content
	}
	// The person's words can hold the closing mark; the context after them
	// begins on the line below the real one.
	end := strings.Index(body, "\n"+shut)
	if end < 0 {
		end = strings.Index(body, shut)
	}
	if end >= 0 {
		body = body[:end]
	}
	return strings.Trim(body, "\r\n")
}

func (rd *reader) response(base trace.Step, rec *record) {
	rd.emit(base, trace.Entry)
	rd.emit(base, trace.Message)
	if rec.Content != "" {
		s := base
		s.Text = rec.Content
		rd.emit(s, trace.Text)
	}
	rd.waiting = rd.waiting[:0]
	for i, tc := range rec.ToolCalls {
		c := &trace.CallStep{ID: fmt.Sprintf("%d.%d", rec.Step, i), Tool: tc.Name, Class: ActClass(tc.Name), Input: tc.Args}
		if rd.content {
			Fill(c)
		}
		rd.waiting = append(rd.waiting, c.ID)
		s := base
		s.Call = c
		rd.emit(s, trace.Call)
	}
}

func (rd *reader) answer(base trace.Step, rec *record) {
	r := &trace.ResultStep{}
	if len(rd.waiting) > 0 {
		r.CallID, rd.waiting = rd.waiting[0], rd.waiting[1:]
	}
	text := unstamped(rec.Content)
	judge(r, rec, text)
	if r.Failed {
		r.Text = text
	}
	if rd.content {
		r.Output = text
	}
	rd.emit(base, trace.Entry)
	base.Result = r
	rd.emit(base, trace.Result)
}

// unstamped is an answer without the lines that say when it was made.
func unstamped(content string) string {
	for _, opening := range []string{"Created At: ", "Completed At: "} {
		if strings.HasPrefix(content, opening) {
			_, content, _ = strings.Cut(content, "\n")
		}
	}
	return content
}

// judge sets whether an answer is a failure: the client's error status, a
// command's nonzero exit status, or the words for a command that never started,
// whose status is that of an answer that went well. A command's own output is
// read only where the client gives no exit status.
func judge(r *trace.ResultStep, rec *record, text string) {
	switch {
	case rec.Status == "ERROR":
		r.Failed = true
		if strings.HasPrefix(text, "Encountered error in step execution: Permission denied") {
			r.Denied = trace.DeniedOther
		}
	case rec.ExitCode != nil:
		r.Failed = *rec.ExitCode != 0
	default:
		r.Failed = strings.HasPrefix(text, "Command failed to run: ")
	}
}
