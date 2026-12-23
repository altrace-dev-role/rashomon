// Package cursor reads the transcripts Cursor keeps of an agent conversation
// (~/.cursor/projects/<project>/agent-transcripts) as trace steps. It is the
// one place Cursor's tool names and the marks it puts around a person's words
// are known; internal/hookio/cursor reads a hook's call through it.
//
// A transcript holds the calls and not their answers, names no session and
// stamps the person's prompts alone. What a call came to is known from the
// hooks or from the disk, never from this file.
package cursor

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/linescan"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// record is one line of a transcript.
type record struct {
	Role    string `json:"role"`
	Message struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

// Read sends one transcript's steps to fn in the order the file records them and
// returns how many lines it stepped over for being longer than
// report.TranscriptMaxLine. A line that does not parse and one that is neither
// side's are passed over. It fills no content field: a call's Command, Paths and
// Changes stay empty.
func Read(r io.Reader, fn func(trace.Step)) (skipped int, err error) { return read(r, fn, false) }

// ReadContent is Read with the content fields filled.
func ReadContent(r io.Reader, fn func(trace.Step)) (skipped int, err error) {
	return read(r, fn, true)
}

func read(r io.Reader, fn func(trace.Step), content bool) (skipped int, err error) {
	sc := linescan.New(r, report.TranscriptInitialBuffer, report.TranscriptMaxLine)
	for sc.Scan() {
		var rec record
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		switch rec.Role {
		case "user":
			person(&rec, fn)
		case "assistant":
			fn(trace.Step{Kind: trace.Entry})
			fn(trace.Step{Kind: trace.Message})
			for _, b := range rec.Message.Content {
				switch b.Type {
				case "text":
					fn(trace.Step{Kind: trace.Text, Text: b.Text})
				case "tool_use":
					c := &trace.CallStep{Tool: b.Name, Class: ActClass(b.Name), Input: b.Input}
					if content {
						Fill(c)
					}
					fn(trace.Step{Kind: trace.Call, Call: c})
				}
			}
		}
	}
	return sc.Skipped(), sc.Err()
}

// person sends a record in the person's slot: an Entry with the stamp of its
// first stamped block, then a line per block of text.
func person(rec *record, fn func(trace.Step)) {
	var lines []trace.Step
	var at time.Time
	for _, b := range rec.Message.Content {
		if b.Type != "text" || b.Text == "" {
			continue
		}
		s := said(b.Text)
		if at.IsZero() {
			at = s.At
		}
		lines = append(lines, s)
	}
	fn(trace.Step{Kind: trace.Entry, At: at})
	for _, s := range lines {
		s.At = at
		fn(s)
	}
}

const (
	stampOpen, stampClose = "<timestamp>", "</timestamp>"
	queryOpen, queryClose = "<user_query>", "</user_query>"
)

// said is one block of the person's slot. The words Cursor marks as the query
// are the person's, and what stands around them is Cursor's context and is left
// out. A block with no such mark is Cursor's when it opens like its context and
// of unknown origin otherwise.
//
// A message a stop hook asks Cursor to continue with is submitted as the
// person's next one. Whether Cursor marks it the same way has not been seen, so
// a consumer that sends such messages drops the ones it sent.
func said(text string) trace.Step {
	s := trace.Step{Kind: trace.Said, Text: text}
	if body, ok := strings.CutPrefix(text, stampOpen); ok {
		if ts, _, ok := strings.Cut(body, stampClose); ok {
			s.At = stamp(ts)
		}
	}
	if _, rest, ok := strings.Cut(text, queryOpen); ok {
		if i := strings.LastIndex(rest, queryClose); i >= 0 {
			rest = rest[:i]
		}
		s.Text, s.Origin = strings.Trim(rest, "\r\n"), trace.OriginPerson
	}
	s.Markup = strings.HasPrefix(strings.TrimSpace(s.Text), "<")
	if s.Origin == trace.OriginUnknown && s.Markup {
		s.Origin = trace.OriginMachine
	}
	return s
}

// stamp reads the time Cursor writes over a prompt, "Monday, Aug 24, 2026, 3:01
// PM (UTC-5)", to the minute; zero when it does not read as one.
func stamp(ts string) time.Time {
	words, zone, ok := strings.Cut(strings.TrimSuffix(strings.TrimSpace(ts), ")"), " (UTC")
	if !ok {
		return time.Time{}
	}
	at, err := time.Parse("Monday, Jan 2, 2006, 3:04 PM", words)
	if err != nil {
		return time.Time{}
	}
	if zone == "" {
		return at
	}
	hours, minutes, _ := strings.Cut(zone[1:], ":")
	h, err := strconv.Atoi(hours)
	m := 0
	if err == nil && minutes != "" {
		m, err = strconv.Atoi(minutes)
	}
	if err != nil {
		return time.Time{}
	}
	offset := time.Duration(h)*time.Hour + time.Duration(m)*time.Minute
	if zone[0] == '-' {
		offset = -offset
	}
	return at.Add(-offset)
}
