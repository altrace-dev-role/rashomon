package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/install"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// `rashomon learn label --closed`, end to end: sessions the real hook and
// post entries recorded, ended by the real end probe, and the ledger read
// back as a fresh reader finds it.

// trigSession is one session in e's project in which the keyed lesson fires:
// the act fails and is run again and passes. It returns the transcript.
func (e *lessonEnv) trigSession(s string) string {
	e.t.Helper()
	transcript := pairTranscript(e.t, s)
	e.start(s)
	e.declare(s, transcript, "toolu_1")
	e.post(s, transcript, "toolu_1", true)
	e.declare(s, transcript, "toolu_2")
	e.post(s, transcript, "toolu_2", false)
	if n := len(e.lessonLines(s)); n != 1 {
		e.t.Fatalf("premise: session %s holds %d lesson lines, want the one its trigger wrote", s, n)
	}
	return transcript
}

// sweepClosed runs the sweep as a terminal does, from the working directory.
func sweepClosed(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if err := cmdLearn([]string{"label", "--closed"}, &out); err != nil {
		t.Fatalf("learn label --closed: %v\n%s", err, out.String())
	}
	return out.String()
}

// pairSessions are the sessions the ledger's pair rows name, each with
// whether one of its rows closes the pair.
func (e *lessonEnv) pairSessions() map[string]bool {
	out := map[string]bool{}
	for _, r := range e.pairLabels() {
		out[r.SessionID] = out[r.SessionID] || r.Closed
	}
	return out
}

// TestLC2_LearnLabelClosedLabelsEachClosedSessionAndLeavesAnOpenOne: the
// sweep labels every closed session of the project that a lesson's line is
// in, with no session id typed. A session still open is left for a later
// run and counted, since a label written now would be of half a session. A
// second run writes nothing and prints no session it has done; once the
// open session ends, the next run labels it.
func TestLC2_LearnLabelClosedLabelsEachClosedSessionAndLeavesAnOpenOne(t *testing.T) {
	e := trigEnv(t)
	e.keyedLesson(learn.ModeCorrective, trigKey)
	e.end("s-done", e.trigSession("s-done"))
	live := e.trigSession("s-live")
	t.Chdir(e.cwd)

	out := sweepClosed(t)
	if got, want := e.pairSessions(), map[string]bool{"s-done": true}; !reflect.DeepEqual(got, want) {
		t.Fatalf("after the sweep the pair rows are of %v, want %v: the closed session's, with its closing row\n%s", got, want, out)
	}
	if !strings.Contains(out, "session s-done") || !strings.Contains(out, trigID) {
		t.Errorf("the sweep printed %q; want the session it labeled and the lesson's row", out)
	}
	if !strings.Contains(out, "1 labeled,") || !strings.Contains(out, "1 still open") {
		t.Errorf("the sweep's last line does not count one labeled and one still open:\n%s", out)
	}
	rows := len(e.pairLabels())

	out = sweepClosed(t)
	if n := len(e.pairLabels()); n != rows {
		t.Errorf("a second sweep wrote %d more rows", n-rows)
	}
	if strings.Contains(out, "session s-done") || !strings.Contains(out, "1 labeled before") {
		t.Errorf("a second sweep printed %q; want no line for a session it has done, and it counted", out)
	}

	e.end("s-live", live)
	out = sweepClosed(t)
	if got, want := e.pairSessions(), map[string]bool{"s-done": true, "s-live": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("after the open session ended the pair rows are of %v, want %v\n%s", got, want, out)
	}
	if l := e.readLedger(); l.Lessons()[0].Tier != learn.TierProbation {
		t.Errorf("the sweep moved the lesson to %s", l.Lessons()[0].Tier)
	}
}

// TestLC2_LearnLabelClosedNamesASessionItCouldNotReadAndGoesOn: a session
// whose steer log does not read, and one whose record does not, are each
// named with why and counted, and the sweep goes on: a closed session that
// reads is still labeled. A directory where a log is read from is a read
// that fails on every platform, and for root too, since the store opens the
// path and reads it.
func TestLC2_LearnLabelClosedNamesASessionItCouldNotReadAndGoesOn(t *testing.T) {
	e := trigEnv(t)
	e.keyedLesson(learn.ModeCorrective, trigKey)
	e.end("s-done", e.trigSession("s-done"))
	e.trigSession("s-records")
	runs := filepath.Join(e.root, store.DirRuns)
	records := filepath.Join(runs, "s-records", store.FileRecords)
	if err := os.Remove(records); err != nil {
		t.Fatalf("premise: the session's record is not at %s: %v", records, err)
	}
	for _, dir := range []string{records, filepath.Join(runs, "s-steer", store.FileSteer)} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(e.cwd)

	out := sweepClosed(t)
	for _, want := range []string{"run s-records: not read:", "run s-steer: not read:", "2 session(s) could not be read", "1 labeled,"} {
		if !strings.Contains(out, want) {
			t.Errorf("the sweep did not print %q:\n%s", want, out)
		}
	}
	if got, want := e.pairSessions(), map[string]bool{"s-done": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("the pair rows are of %v, want %v: the session that reads, labeled though two do not\n%s", got, want, out)
	}
}

// TestLC2_LearnLabelClosedLabelsOnlyThisProjectsSessions: a store holds the
// sessions of every project, and a mined lesson's id is the same in two
// projects that made the same mistake. The sweep, run in one project,
// writes no row for a session of the other.
func TestLC2_LearnLabelClosedLabelsOnlyThisProjectsSessions(t *testing.T) {
	e := trigEnv(t)
	e.keyedLesson(learn.ModeCorrective, trigKey)
	other := *e
	other.cwd = t.TempDir()
	other.project = strings.TrimSuffix(baseline.FileName(baseline.Key(other.cwd)), baseline.FileExt)
	other.keyedLesson(learn.ModeCorrective, trigKey)
	other.end("s-theirs", other.trigSession("s-theirs"))
	e.end("s-ours", e.trigSession("s-ours"))
	t.Chdir(e.cwd)

	out := sweepClosed(t)
	if got, want := e.pairSessions(), map[string]bool{"s-ours": true}; !reflect.DeepEqual(got, want) {
		t.Errorf("the sweep in one project wrote pair rows of %v, want %v\n%s", got, want, out)
	}
	if strings.Contains(out, "s-theirs") {
		t.Errorf("the sweep named another project's session:\n%s", out)
	}
	if got := other.pairSessions(); len(got) != 0 {
		t.Errorf("the other project's ledger was written: %v", got)
	}
}

// end is the plan session's SessionEnd probe.
func (s *planSession) end() {
	s.t.Helper()
	head := newBenchHead("SessionEnd")
	head.CWD = s.project
	in := benchJSON(s.t, struct {
		benchHead
		Reason string `json:"reason"`
	}{head, "exit"})
	var stderr bytes.Buffer
	if code := cmdProbe([]string{"end", install.Marker, s.id}, bytes.NewReader(in), io.Discard, &stderr); code != exitOK {
		s.t.Fatalf("probe end: exit %d, stderr %q", code, stderr.String())
	}
}

// TestLC2_LearnLabelClosedLabelsAGraphRecordOnceItsSessionIsClosed: the
// sweep also labels the records a graph brief gave (labelSession's rows),
// and only once the session is closed: a record's label is written once, so
// one written while the agent is still working would stand on what it had
// written so far.
func TestLC2_LearnLabelClosedLabelsAGraphRecordOnceItsSessionIsClosed(t *testing.T) {
	s := leaveSession(t)
	s.declareLand("toolu_w1", cfGraph, kindGraphFunc)
	last := func() (learn.Label, bool) {
		l, err := learn.OpenReadOnly(s.root, strings.TrimSuffix(baseline.FileName(baseline.Key(s.project)), baseline.FileExt))
		if err != nil || l.Quarantined {
			t.Fatalf("the ledger after the sweep: %v, quarantined %v", err, l != nil && l.Quarantined)
		}
		return l.Last("dec:d1")
	}
	out := sweepClosed(t)
	if lb, ok := last(); ok {
		t.Fatalf("the session is open and its record was labeled %s\n%s", lb.Label, out)
	}
	s.end()
	out = sweepClosed(t)
	if lb, ok := last(); !ok || lb.Label != steer.LabelConfirmed || lb.SessionID != benchSessionID {
		t.Errorf("after the session's end the record's label is %+v (%v), want confirmed for the session\n%s", lb, ok, out)
	}
	if !strings.Contains(out, "session "+benchSessionID) || !strings.Contains(out, "1 labeled,") {
		t.Errorf("the sweep that labeled the record does not print the session and count it labeled:\n%s", out)
	}
	out = sweepClosed(t)
	if strings.Contains(out, "session "+benchSessionID) || !strings.Contains(out, "1 labeled before") {
		t.Errorf("a sweep after the record was labeled printed %q; want no line for the session, and it counted as labeled before", out)
	}
}
