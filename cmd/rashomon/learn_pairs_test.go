package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/report"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
	"github.com/altrace-dev-role/rashomon/internal/trace"
)

// The pair writer behind `rashomon learn label SESSION`, end to end (row 8
// of LEARNING.md section 16): a keyed lesson approved through the ledger,
// the real hook and post entries on a session that fires it, a transcript
// the real reader reads, and labels.ndjson read back.

// pairTranscript writes the session's transcript: the act fails (toolu_1)
// and is run again and passes (toolu_2), with the words between them that a
// real one holds.
func pairTranscript(t *testing.T, session string) string {
	t.Helper()
	call := func(id string) string {
		return `{"type":"assistant","sessionId":"` + session + `","cwd":"/w","message":{"content":[{"type":"text","text":"Running the tests."},` +
			`{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":"` + trigCmd + `"}}]}}` + "\n"
	}
	result := func(id string, bad bool, out string) string {
		b, err := json.Marshal(map[string]any{"type": "user", "sessionId": session, "message": map[string]any{
			"content": []map[string]any{{"type": "tool_result", "tool_use_id": id, "is_error": bad, "content": out}}}})
		if err != nil {
			t.Fatal(err)
		}
		return string(b) + "\n"
	}
	path := filepath.Join(t.TempDir(), session+".jsonl")
	body := call("toolu_1") + result("toolu_1", true, trigErr) + call("toolu_2") + result("toolu_2", false, "3 passed")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestLearnPairs_ATranscriptNotReadWholeLabelsNothing (W10 M5): a line that is
// no JSON, one over the longest a reader takes, and a message of more blocks
// than are read each leave out what may be the second mistake, so the session
// has no steps to label. A last line its writer has not finished is no loss.
// Break: drop the reader's count.
func TestLearnPairs_ATranscriptNotReadWholeLabelsNothing(t *testing.T) {
	whole, err := os.ReadFile(pairTranscript(t, "sess-w10"))
	if err != nil {
		t.Fatal(err)
	}
	blocks := strings.Repeat(`{"type":"text","text":"a"},`, trace.MaxList) + `{"type":"text","text":"the last"}`
	for name, c := range map[string]struct {
		more string
		ok   bool
	}{
		"whole":                  {"", true},
		"a last line unfinished": {`{"type":"assistant","mess`, true},
		"a torn line":            {`{"type":"assistant","mess` + "\n", false},
		"a line too long":        {`{"type":"assistant","pad":"` + strings.Repeat("x", report.TranscriptMaxLine) + `"}` + "\n", false},
		"a message of too many":  {`{"type":"assistant","sessionId":"sess-w10","message":{"content":[` + blocks + `]}}` + "\n", false},
	} {
		path := filepath.Join(t.TempDir(), "s.jsonl")
		if err := os.WriteFile(path, append(slices.Clone(whole), c.more...), 0o600); err != nil {
			t.Fatal(err)
		}
		steps, err := pairSteps(&store.Run{Declarations: []store.Declaration{{TranscriptPath: path}}})
		if (err == nil) != c.ok || (len(steps) > 0) != c.ok {
			t.Errorf("%s: %d steps, %v", name, len(steps), err)
		}
		if !c.ok && err != nil && !strings.Contains(err.Error(), "could not be read whole") {
			t.Errorf("%s: %v does not say why", name, err)
		}
	}
}

// declare runs the real hook entry for one call of trigCmd, so the record
// holds the call's seq and the transcript's path, as a session's does.
func (e *lessonEnv) declare(session, transcript, useID string) {
	e.t.Helper()
	in := benchJSON(e.t, benchToolPayload{
		benchHead: benchHead{session, transcript, e.cwd, "default", "PreToolUse"},
		PromptID:  "prompt-1", ToolName: "Bash", ToolInput: json.RawMessage(`{"command":"` + trigCmd + `"}`), ToolUseID: useID,
	})
	var stderr bytes.Buffer
	if code := hookOnly([]string{install.Marker, e.installID}, bytes.NewReader(in), &stderr); code != exitOK {
		e.t.Fatalf("hook %s: exit %d, stderr %q", useID, code, stderr.String())
	}
}

// end is the session's SessionEnd probe.
func (e *lessonEnv) end(session, transcript string) {
	e.t.Helper()
	in := benchJSON(e.t, struct {
		benchHead
		Reason string `json:"reason"`
	}{benchHead{session, transcript, e.cwd, "default", "SessionEnd"}, "exit"})
	var stderr bytes.Buffer
	if code := cmdProbe([]string{"end", install.Marker, e.installID}, bytes.NewReader(in), io.Discard, &stderr); code != exitOK {
		e.t.Fatalf("probe end %s: exit %d, stderr %q", session, code, stderr.String())
	}
}

// label runs the verb as a terminal does, from the project's directory.
func (e *lessonEnv) label(session string) string {
	e.t.Helper()
	var out bytes.Buffer
	if err := cmdLearn([]string{"label", session}, &out); err != nil {
		e.t.Fatalf("learn label %s: %v\n%s", session, err, out.String())
	}
	return out.String()
}

// readLedger is the ledger as a fresh reader finds it, which also says the
// state the writer left is signed.
func (e *lessonEnv) readLedger() *learn.Ledger {
	e.t.Helper()
	l, err := learn.OpenReadOnly(e.root, e.project)
	if err != nil {
		e.t.Fatal(err)
	}
	if l.Quarantined {
		e.t.Fatal("the writer left the ledger's state unsigned: a fresh reader quarantines it")
	}
	return l
}

// pairLabels are the ledger's version 3 rows.
func (e *lessonEnv) pairLabels() []learn.LabelV3 {
	e.t.Helper()
	var out []learn.LabelV3
	for _, r := range e.readLedger().LabelRows() {
		if r.V == 3 {
			out = append(out, r)
		}
	}
	return out
}

// recordSeqs are the record's seqs of a call: its declaration's and its
// execution's.
func (e *lessonEnv) recordSeqs(session, useID string) (declared, executed int64) {
	e.t.Helper()
	st, err := store.Open(e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	run, err := st.ReadRun(session)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, d := range run.Declarations {
		if d.ToolUseID == useID {
			declared = d.Seq
		}
	}
	for _, x := range run.Executions {
		if x.ToolUseID == useID && x.Seq != nil {
			executed = *x.Seq
		}
	}
	if declared == 0 || executed == 0 {
		e.t.Fatalf("the record holds no seq for %s: declared %d, executed %d", useID, declared, executed)
	}
	return declared, executed
}

// TestROW8_LearnLabelWritesThePairsRows: after a session in which a keyed
// lesson fired at its trigger, `rashomon learn label SESSION` appends the
// pair's version 3 row. The row's seqs are the record's: the trigger is the
// seq the steer line holds (the failed call's execution), the evidence is
// the seq of the call that ran the act again, and the row's own seq is the
// last the session reached. The arm is the line's, in both arms. A second
// run with nothing new writes nothing; once the session's end is recorded,
// the next run writes the one closing row and no run after it writes more.
// The rows move no tier and leave the state signed.
func TestROW8_LearnLabelWritesThePairsRows(t *testing.T) {
	for _, held := range []bool{false, true} {
		e := trigEnv(t)
		s := sessionIn(t, held)
		transcript := pairTranscript(t, s)
		e.start(s)
		e.keyedLesson(learn.ModeCorrective, trigKey)
		e.declare(s, transcript, "toolu_1")
		e.post(s, transcript, "toolu_1", true)
		e.declare(s, transcript, "toolu_2")
		e.post(s, transcript, "toolu_2", false)
		var line struct {
			AfterSeq int64 `json:"after_seq"`
		}
		if lines := e.lessonLines(s); len(lines) != 1 {
			t.Fatalf("held %v: lines %v, want the one the trigger wrote", held, e.lessonSummary(s))
		}
		for _, b := range e.rawSteer(s) {
			if bytes.Contains(b, []byte(`"learned-fact"`)) {
				if err := json.Unmarshal(b, &line); err != nil {
					t.Fatal(err)
				}
			}
		}
		_, failed := e.recordSeqs(s, "toolu_1")
		retried, last := e.recordSeqs(s, "toolu_2")
		if line.AfterSeq != failed {
			t.Fatalf("held %v: the line's after_seq is %d, the failed call's execution is at %d", held, line.AfterSeq, failed)
		}
		t.Chdir(e.cwd)

		out := e.label(s)
		want := learn.LabelV3{V: 3, LessonID: trigID, SessionID: s, Seq: last, Label: steer.LabelConfirmed, Rule: learn.RuleV2,
			EvidenceSeq: int(retried), Arm: learn.ArmTreated, Mode: learn.ModeCorrective, TriggerSeq: int(failed),
			Given: []int64{failed}, Opportunities: 1}
		if held {
			want.Arm = learn.ArmHoldout
		}
		rows := e.pairLabels()
		if len(rows) != 1 {
			t.Fatalf("held %v: learn label wrote %d version 3 rows, want one\n%s", held, len(rows), out)
		}
		want.AtUnixMS = rows[0].AtUnixMS
		if !reflect.DeepEqual(rows[0], want) || want.AtUnixMS == 0 {
			t.Fatalf("held %v: row %+v\nwant %+v", held, rows[0], want)
		}
		if !strings.Contains(out, trigID) || !strings.Contains(out, string(steer.LabelConfirmed)) || !strings.Contains(out, want.Arm) {
			t.Errorf("held %v: the verb printed %q; want the lesson, its label and its arm", held, out)
		}

		e.label(s)
		if rows := e.pairLabels(); len(rows) != 1 {
			t.Fatalf("held %v: a second run with nothing new wrote %+v", held, rows[1:])
		}

		e.end(s, transcript)
		out = e.label(s)
		rows = e.pairLabels()
		if len(rows) != 2 || !rows[1].Closed || rows[1].Label != steer.LabelConfirmed || rows[1].TriggerSeq != int(failed) || rows[1].Arm != want.Arm {
			t.Fatalf("held %v: after the session's end the rows are %+v; want one closing row more, still confirmed\n%s", held, rows, out)
		}
		if !strings.Contains(out, "closed") {
			t.Errorf("held %v: the closing run printed %q; want it to say the pair closed", held, out)
		}
		e.label(s)
		if rows := e.pairLabels(); len(rows) != 2 {
			t.Errorf("held %v: a closed pair was written again: %+v", held, rows[2:])
		}

		l := e.readLedger()
		if ls := l.Lessons(); len(ls) != 1 || ls[0].Tier != learn.TierProbation || l.Tally(trigID).Fires != 0 {
			t.Errorf("held %v: the pair's rows moved the lesson: %+v, tally %+v", held, ls, l.Tally(trigID))
		}
	}
}

// TestROW8_APairsStepsAreTheMainAgentsTranscript: the steps a pair is labeled
// over are read from the transcript the main agent's newest declaration
// names. A subagent's declaration names a transcript of its own and is
// passed over, the newest of the record included: a lesson's trigger fires
// at the main agent's calls only. A record that names no transcript of the
// main agent's says so, and opens nothing.
func TestROW8_APairsStepsAreTheMainAgentsTranscript(t *testing.T) {
	main := pairTranscript(t, "s-main")
	sub := filepath.Join(t.TempDir(), "sub.jsonl")
	call := `{"type":"assistant","sessionId":"s-main","cwd":"/w","message":{"content":[{"type":"text","text":"Looking."},` +
		`{"type":"tool_use","id":"toolu_9","name":"Bash","input":{"command":"go version"}}]}}` + "\n"
	if err := os.WriteFile(sub, []byte(call), 0o600); err != nil {
		t.Fatal(err)
	}
	of := func(ds ...store.Declaration) ([]trace.Step, error) { return pairSteps(&store.Run{Declarations: ds}) }
	want, err := of(store.Declaration{TranscriptPath: main})
	other, oerr := of(store.Declaration{TranscriptPath: sub})
	if err != nil || oerr != nil || len(other) == 0 || len(want) <= len(other) {
		t.Fatalf("premise: the two transcripts read as %d and %d steps (%v, %v); want the main agent's the longer", len(want), len(other), err, oerr)
	}
	agent := "agent-1"
	got, err := of(store.Declaration{TranscriptPath: main}, store.Declaration{AgentID: &agent, TranscriptPath: sub})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("a subagent's declaration is the newest: %d steps (%v), want the main agent's %d", len(got), err, len(want))
	}
	for name, ds := range map[string][]store.Declaration{
		"no declaration":               nil,
		"a subagent's alone":           {{AgentID: &agent, TranscriptPath: sub}},
		"one that names no transcript": {{}},
	} {
		if steps, err := of(ds...); !errors.Is(err, errNoTranscript) || steps != nil {
			t.Errorf("%s: %d steps, err %v; want none and errNoTranscript", name, len(steps), err)
		}
	}
}

// TestROW8_AStepsSeqIsTheFirstTheRecordHoldsOfItsCall: a hook that fired
// twice for one call leaves two records of it. A step's seq is the first
// one's, for a call and for a result, so a pair's trigger is placed where
// the record first held it; a step the record holds nothing of has 0.
func TestROW8_AStepsSeqIsTheFirstTheRecordHoldsOfItsCall(t *testing.T) {
	seq := func(n int64) *int64 { return &n }
	run := &store.Run{
		Declarations: []store.Declaration{{ToolUseID: "t1", Seq: 4}, {ToolUseID: "t1", Seq: 9}},
		Executions:   []store.Execution{{ToolUseID: "t1", Seq: seq(5)}, {ToolUseID: "t1", Seq: seq(12)}},
	}
	steps := []trace.Step{
		{Kind: trace.Call, Call: &trace.CallStep{ID: "t1"}},
		{Kind: trace.Result, Result: &trace.ResultStep{CallID: "t1"}},
		{Kind: trace.Text, Text: "words"},
		{Kind: trace.Call, Call: &trace.CallStep{ID: "t2"}},
	}
	if got, want := pairSeqs(run, steps), []int64{4, 5, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("the seqs of a call the record holds twice: %v, want %v", got, want)
	}
}
