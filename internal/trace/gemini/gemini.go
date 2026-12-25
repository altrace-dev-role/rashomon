// Package gemini reads the transcripts Google's Antigravity and its command line
// keep of a conversation (transcript_full.jsonl under ~/.gemini) as trace steps.
// It is the one place that agent's tool names, record types and the words of its
// answers are known; internal/hookio/gemini reads a hook's call through it.
//
// The file names no session and no directory, and gives a call no id: an answer
// is matched to its call by the step it is written at, and by order where the
// steps do not say.
package gemini

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// record is one line of a transcript. Step is nil for a record that names no
// step, which is not the first one. ToolCalls is a list of calls, read one at a
// time and never decoded whole (trace.List).
type record struct {
	Step      *int            `json:"step_index"`
	Source    string          `json:"source"`
	Type      string          `json:"type"`
	Status    string          `json:"status"`
	CreatedAt string          `json:"created_at"`
	Content   string          `json:"content"`
	ExitCode  *int            `json:"exit_code"`
	ToolCalls json.RawMessage `json:"tool_calls"`
}

// toolCall is one call of a response.
type toolCall struct {
	Name string          `json:"name"`
	Args json.RawMessage `json:"args"`
}

// Read sends one transcript's steps to fn in the order the file records them and
// returns how many lines it did not read whole: those stepped over for being
// longer than report.TranscriptMaxLine, those that are no JSON (trace.Records),
// those whose calls are no list, and those read short for holding more than
// trace.MaxList calls. A record that holds no words and no call is passed over.
// It fills no content field: a call's
// Command, Paths and Changes and an answer's Output stay empty.
func Read(r io.Reader, fn func(trace.Step)) (skipped int, err error) { return read(r, fn, false) }

// ReadContent is Read with the content fields filled.
func ReadContent(r io.Reader, fn func(trace.Step)) (skipped int, err error) {
	return read(r, fn, true)
}

func read(r io.Reader, fn func(trace.Step), content bool) (skipped int, err error) {
	rd := reader{fn: fn, content: content}
	sc := trace.NewRecords(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Next() {
		var rec record
		if !sc.Decode(&rec) {
			continue
		}
		if !trace.ListOrNone(rec.ToolCalls) {
			rd.cut++
		}
		rd.record(&rec)
	}
	return sc.Skipped() + rd.cut, sc.Err()
}

type reader struct {
	fn      func(trace.Step)
	content bool
	// responses counts the responses read. It is what a call's id is made of:
	// the file gives a call none, and the step a response is written at can
	// be missing or written twice, so an id made of it would name two calls.
	responses int
	// waiting are the ids of the last response's calls, in the order made. A
	// response starts it again, so a call that never got an answer costs its
	// own and no later call's.
	waiting []string
	// answered says of each call in waiting whether an answer has been given
	// to it. Answers come in any order, so the oldest call still waiting is
	// the first not answered, which no count of the answers gives.
	answered []bool
	// from is the step the last response was written at, nil when it names
	// none.
	from *int
	// last is the step of the last answer and lastID the call it was given
	// to: a step written again is that answer once more.
	last   *int
	lastID string
	// cut counts the records read short of their last call, or of all of them.
	cut int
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
	case rec.Content == "" || rec.Source == "":
		// No words, or nobody the client names as their source: every
		// record of the client's says whose it is, so a line with content and
		// no source is some other program's and not a message to the model.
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
	rd.answered = rd.answered[:0]
	rd.from, rd.last, rd.lastID = rec.Step, nil, ""
	rd.responses++
	list, _ := trace.List[toolCall](rec.ToolCalls)
	var tc toolCall
	for i := 0; list.Next(&tc); i++ {
		c := &trace.CallStep{ID: fmt.Sprintf("%d.%d", rd.responses, i), Tool: tc.Name, Class: ActClass(tc.Name), Input: tc.Args}
		if rd.content {
			Fill(c)
		}
		rd.waiting, rd.answered = append(rd.waiting, c.ID), append(rd.answered, false)
		s := base
		s.Call = c
		if rd.content && c.Class == trace.ActExec {
			// The file names no directory of the session's; a command names
			// the one it runs in, which its words are read against.
			s.Cwd = Dir(tc.Args)
		}
		rd.emit(s, trace.Call)
	}
	if list.Cut() {
		rd.cut++
	}
}

// pair is the id of the call an answer is of, "" when no call waits for it.
// The client writes a response's answers at the steps that follow the
// response's own, one for each call in the order made, so an answer at such a
// step is of the call that many places in, whatever order the answers were
// written in. A step written again is the same answer brought up to date: it
// is of the same call, and takes no other's. An answer that names no step, or
// one past the response's calls, is of the oldest call still waiting: the
// first that no answer was given to, which answers by their steps may have
// left behind them (W7C-Diff-1 #8).
func (rd *reader) pair(step *int) string {
	if step != nil && rd.last != nil && *step == *rd.last {
		return rd.lastID
	}
	at := -1
	if step != nil && rd.from != nil && *step > *rd.from {
		// How far apart two ints are is not always an int: taken as one, the
		// step before a response at the largest step wrapped to the step after.
		if i := uint(*step) - uint(*rd.from) - 1; i < uint(len(rd.waiting)) {
			at = int(i)
		}
	}
	if at < 0 {
		at = slices.Index(rd.answered, false)
	}
	id := ""
	if at >= 0 {
		id, rd.answered[at] = rd.waiting[at], true
	}
	rd.last, rd.lastID = step, id
	return id
}

func (rd *reader) answer(base trace.Step, rec *record) {
	r := &trace.ResultStep{CallID: rd.pair(rec.Step)}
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
// read only where the client gives no exit status. The answer of a command that
// has not ended is neither (trace.ResultStep.Running): the client writes the
// step again when it has.
func judge(r *trace.ResultStep, rec *record, text string) {
	switch {
	case rec.Status == "ERROR":
		r.Failed = true
		if strings.HasPrefix(text, "Encountered error in step execution: Permission denied") {
			r.Denied = trace.DeniedOther
		}
	case rec.Status == "RUNNING":
		r.Running = true
	case rec.ExitCode != nil:
		r.Failed = *rec.ExitCode != 0
	default:
		r.Failed = strings.HasPrefix(text, "Command failed to run: ")
	}
}
