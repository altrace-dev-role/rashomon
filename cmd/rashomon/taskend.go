package main

import (
	"bytes"
	"strconv"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/store"
)

// taskEnd is one background command's end as a task notification states it
// (card BG-OUTCOME phase 1): the launching call's id, the outcome its status
// word names (store.ExecOK for completed, store.ExecFailed for failed) and
// the exit code the summary ends with.
type taskEnd struct {
	id      string
	outcome string
	exit    int
}

const (
	taskOpen     = "<task-notification>"
	taskClose    = "</task-notification>"
	summaryOpen  = "<summary>"
	summaryClose = "</summary>"
	// maxTaskEnds bounds the ends one prompt keeps: each is an ordered append
	// on the prompt's path, and no turn ends that many commands at once.
	maxTaskEnds = 16
)

// taskEnds reads the ends a prompt states, when the prompt is nothing but
// task notifications (Claude Code's text for an ended background task,
// handed to UserPromptSubmit in an idle turn or as a queued command
// mid-turn). Text that quotes a notification is a person's, and is not
// read. A block whose status or summary is not one of the closed forms is
// passed over: "completed (exit code 0)", "completed (exit code 0: ...)" or
// "failed with exit code N" at the summary's end, after the agent's
// description, which is never read for a code. A subagent's or a
// workflow's end ("Agent ... finished") names no exit code, and is passed
// over. Nothing of the prompt is kept but the three fields.
//
// The summary holds the agent's own description of its command, so a
// description may itself close the summary and the notification and open
// another that names any call's id (STORE-1). The prompt is therefore read
// from the outside in. A passed end is kept only from a prompt that is one
// notification, with one opening tag and one closing tag, and is read as
// readTaskEnd reads it: the id and status from the text the harness wrote
// ahead of the summary, never from inside it. A prompt with more than one
// block may be several ends or one whose description wrote the others, and
// the two cannot be told apart, so it keeps failed ends only: a forged
// failure can turn a run red, never green. Ends are kept once per id, and
// maxTaskEnds at most.
func taskEnds(prompt []byte) []taskEnd {
	rest := bytes.TrimSpace(prompt)
	if !bytes.HasPrefix(rest, []byte(taskOpen)) || !bytes.HasSuffix(rest, []byte(taskClose)) {
		return nil
	}
	if bytes.Count(rest, []byte(taskOpen)) == 1 && bytes.Count(rest, []byte(taskClose)) == 1 {
		if end, ok := readTaskEnd(rest[len(taskOpen) : len(rest)-len(taskClose)]); ok {
			return []taskEnd{end}
		}
		return nil
	}
	var ends []taskEnd
	seen := map[string]bool{}
	for len(rest) > 0 {
		if !bytes.HasPrefix(rest, []byte(taskOpen)) {
			return nil
		}
		block, after, ok := bytes.Cut(rest[len(taskOpen):], []byte(taskClose))
		if !ok {
			return nil
		}
		if end, ok := readTaskEnd(block); ok && end.outcome == store.ExecFailed && !seen[end.id] && len(ends) < maxTaskEnds {
			seen[end.id] = true
			ends = append(ends, end)
		}
		rest = bytes.TrimSpace(after)
	}
	return ends
}

// readTaskEnd is one block's end, false where a field is missing or not in
// its closed form. The id and the status are read from the text before the
// first <summary>, which the harness writes, and the summary runs from there
// to the last </summary>, with nothing after it: a tag the description
// wrote inside the summary names no id and no status, and cannot end the
// summary early. A completed end is one that exited 0; "completed" with any
// other code says two things, and is passed over.
func readTaskEnd(block []byte) (taskEnd, bool) {
	head, summary, ok := bytes.Cut(block, []byte(summaryOpen))
	if !ok {
		return taskEnd{}, false
	}
	last := bytes.LastIndex(summary, []byte(summaryClose))
	if last < 0 || len(bytes.TrimSpace(summary[last+len(summaryClose):])) > 0 {
		return taskEnd{}, false
	}
	summary = summary[:last]
	id, status := taskTag(head, "tool-use-id"), taskTag(head, "status")
	if len(id) == 0 || bytes.ContainsAny(id, "<> \t\n") {
		return taskEnd{}, false
	}
	var code []byte
	outcome := store.ExecOK
	switch string(status) {
	case "completed":
		i := bytes.LastIndex(summary, []byte(" completed (exit code "))
		if i < 0 || !bytes.HasSuffix(summary, []byte(")")) {
			return taskEnd{}, false
		}
		code = summary[i+len(" completed (exit code ") : len(summary)-1]
		if c, _, found := bytes.Cut(code, []byte(": ")); found {
			code = c
		}
	case "failed":
		outcome = store.ExecFailed
		i := bytes.LastIndex(summary, []byte(" failed with exit code "))
		if i < 0 {
			return taskEnd{}, false
		}
		code = summary[i+len(" failed with exit code "):]
	default:
		return taskEnd{}, false
	}
	n, err := strconv.Atoi(string(code))
	if err != nil || n < 0 || n > 255 || outcome == store.ExecOK && n != 0 {
		return taskEnd{}, false
	}
	return taskEnd{id: string(id), outcome: outcome, exit: n}, true
}

// taskTag is the text of head's one <name>...</name>, nil with none or with
// more than one: a head that names two ids or two statuses is not the
// harness's.
func taskTag(head []byte, name string) []byte {
	open := []byte("<" + name + ">")
	if bytes.Count(head, open) != 1 {
		return nil
	}
	_, v, _ := bytes.Cut(head, open)
	v, _, ok := bytes.Cut(v, []byte("</"+name+">"))
	if !ok {
		return nil
	}
	return v
}

// keepTaskEnds appends an outcome_join for each end the prompt states. A
// failed append is dropped: the run reads as launched, as before the card.
func keepTaskEnds(st *store.Store, sessionID string, prompt []byte, now time.Time) {
	if sessionID == "" {
		return
	}
	for _, end := range taskEnds(prompt) {
		_ = st.AppendRecord(sessionID, store.NewOutcomeJoin(sessionID, end.id, end.outcome, end.exit,
			store.SourceTaskNotification, store.ParserTaskNotification, now.UnixMilli()))
	}
}
