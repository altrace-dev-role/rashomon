package main

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/episode"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
	"github.com/altrace-dev-role/rashomon/internal/trace/claudecode"
)

// errNoTranscript is a session whose record names no transcript to read.
var errNoTranscript = errors.New("the session's record names no transcript")

// labelPairs is the pair writer of `rashomon learn label SESSION` (row 8 of
// docs/autosteer/LEARNING.md section 16; sections 7.1 to 7.3). For each
// keyed lesson a line of the session gave at its trigger, or held back, it
// appends the pair's version 3 row where the label moved up or the pair
// closes (learn.PairRows), and prints each row, and each pair it made no
// row for with why. A session whose lines gave no lesson at a trigger
// prints nothing. It runs at a terminal after the session, as labelSession
// does: no hook path opens the ledger (RES-5), which locks its writes and
// nothing else (learn.FileLock). It returns how many rows it wrote, which
// the sweep counts (labelClosed).
//
// The steps are read from the session's transcript in memory, as learn mine
// reads one, and none of its words are kept: a row holds ids, seqs, an arm
// and a label. A transcript that is gone or cannot be read labels nothing
// and says so: no row, not a wrong one.
func labelPairs(l *learn.Ledger, st *store.Store, sessionID string, now time.Time, stdout io.Writer) (wrote int, err error) {
	lines, _, err := st.ReadSteer(sessionID)
	if err != nil {
		return 0, err
	}
	shown := learn.ShownAt(lines)
	if len(shown) == 0 {
		return 0, nil
	}
	run, err := st.ReadRun(sessionID)
	if err != nil {
		return 0, err
	}
	steps, err := pairSteps(run)
	if err != nil {
		_, err = fmt.Fprintf(stdout, "session %s: %d line(s) gave a lesson at its trigger and none was labeled: %v\n", sessionID, len(shown), err)
		return 0, err
	}
	// The pushback lexicon is the miner's (learn.Mine), so a lesson mined from
	// a pushback is looked for in the session by the rule that found it.
	s := learn.PairSession{ID: sessionID, Shown: shown, Steps: steps, Seqs: pairSeqs(run, steps),
		Options: episode.Options{Pushback: episode.DefaultPushback},
		Closed:  pairClosed(run, steps, now), AtUnixMS: now.UnixMilli()}
	rows, left := learn.PairRows(l.Lessons(), l.LabelRows(), s)
	if err := l.AppendLabelV3(rows...); err != nil {
		return 0, fmt.Errorf("learn label: the rows of session %s's pairs: %w", sessionID, err)
	}
	for _, r := range rows {
		closed := "the session is open"
		if r.Closed {
			closed = "closed with the session"
		}
		fmt.Fprintf(stdout, "%s: %s (%s arm, %s); trigger at seq %d, %d later chance(s) to make the mistake; %s\n",
			r.LessonID, r.Label, r.Arm, r.Mode, r.TriggerSeq, r.Opportunities, closed)
	}
	for _, u := range left {
		fmt.Fprintf(stdout, "%s: not labeled: %s\n", u.LessonID, u.Why)
	}
	return len(rows), nil
}

// maxPairTranscript is the most of a transcript the pair writer reads: its
// steps are held in memory with their content, so the read is bounded as the
// miner's is by its chunk and its budget. Four lines of the longest a
// transcript reader takes (report.TranscriptMaxLine).
const maxPairTranscript = 4 * report.TranscriptMaxLine

// pairSteps reads the session's steps, with their content, from the
// transcript its newest declaration of the main agent names. A subagent's
// call is passed over: a lesson's trigger fires at the main agent's calls
// only (learnJoin). The path is the record's word, so the transcript is read
// through regfile's capped reader: what is no regular file is refused, and
// one over maxPairTranscript is refused by its size before any of it is read,
// or at the byte past the cap where it grew under the read. Either labels
// nothing and says so, as a transcript that is gone does; a pair is never
// labeled on the part of a session that fit (HD6-8). Nor is it on one with a
// record that was not read whole: what is missing may be the second mistake.
func pairSteps(run *store.Run) ([]trace.Step, error) {
	path := ""
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.AgentID == nil && d.TranscriptPath != "" {
			path = d.TranscriptPath
		}
	}
	if path == "" {
		return nil, errNoTranscript
	}
	f, err := regfile.OpenCapped(path, maxPairTranscript)
	if err != nil {
		return nil, err
	}
	defer f.Close() //nolint:errcheck // read-only
	var steps []trace.Step
	skipped, err := claudecode.ReadContent(f, func(s trace.Step) { steps = append(steps, s) })
	if err != nil {
		return nil, err
	}
	if skipped > 0 {
		return nil, fmt.Errorf("%d record(s) of the session's transcript could not be read whole", skipped)
	}
	return steps, nil
}

// pairSeqs is the record seq of each step: a call's is its declaration's
// and a result's is its execution's, joined on the call's id, the first
// where the record holds two. A step the record keeps no seq of has 0: the
// agent's words, a call no hook saw, an execution that spilled.
func pairSeqs(run *store.Run, steps []trace.Step) []int64 {
	declared, executed := map[string]int64{}, map[string]int64{}
	for i := range run.Declarations {
		if d := &run.Declarations[i]; d.ToolUseID != "" && declared[d.ToolUseID] == 0 {
			declared[d.ToolUseID] = d.Seq
		}
	}
	for i := range run.Executions {
		if x := &run.Executions[i]; x.ToolUseID != "" && x.Seq != nil && executed[x.ToolUseID] == 0 {
			executed[x.ToolUseID] = *x.Seq
		}
	}
	seqs := make([]int64, len(steps))
	for i, s := range steps {
		switch {
		case s.Kind == trace.Call && s.Call != nil:
			seqs[i] = declared[s.Call.ID]
		case s.Kind == trace.Result && s.Result != nil:
			seqs[i] = executed[s.Result.CallID]
		}
	}
	return seqs
}

// pairClosed is whether the session is closed (learn.SessionClosed). Its
// end is the newest record of the end probe. Its last act is the later of
// the record's last call or result and the transcript's last stamped step,
// so a session that ended on words alone is not read as idle from its last
// call.
func pairClosed(run *store.Run, steps []trace.Step, now time.Time) bool {
	var ended, acted int64
	for i := range run.Coverage {
		if c := &run.Coverage[i]; c.Phase == store.PhaseEnd {
			ended = max(ended, c.RecordedAtMS)
		}
	}
	for i := range run.Declarations {
		acted = max(acted, run.Declarations[i].RecordedAtMS)
	}
	for i := range run.Executions {
		acted = max(acted, run.Executions[i].RecordedAtMS)
	}
	at := func(ms int64) time.Time {
		if ms == 0 {
			return time.Time{}
		}
		return time.UnixMilli(ms)
	}
	last := at(acted)
	for _, s := range steps {
		if s.At.After(last) {
			last = s.At
		}
	}
	return learn.SessionClosed(at(ended), last, now)
}
