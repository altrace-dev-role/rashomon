package store

import (
	"path/filepath"
	"strings"
	"testing"
)

// ownEventRecords is one record of each kind a Stop's judge reads facts of a
// call from, for session.
func ownEventRecords(session string) map[string]SeqRecord {
	zero := 0
	return map[string]SeqRecord{
		TypeAfterHit:      NewAfterHit(session, "PostToolUse", "spec:r", "sha256:1", 1, &zero, true, "cwd:1", false, 1),
		TypeThenCheck:     NewThenCheck(session, "spec:r", "sha256:1", 1, ThenYes, 1),
		TypeUnitBriefMiss: NewUnitBriefMiss(session, 1, "sha256:u", UnitBriefAbsent, 1),
		TypeOutcomeJoin:   NewOutcomeJoin(session, "toolu_1", ExecOK, 0, SourceTaskNotification, ParserTaskNotification, 1),
	}
}

// ownEventCounts is how many records of each of the four kinds run holds.
func ownEventCounts(run *Run) map[string]int {
	return map[string]int{TypeAfterHit: len(run.AfterHits), TypeThenCheck: len(run.ThenChecks),
		TypeUnitBriefMiss: len(run.UnitBriefMisses), TypeOutcomeJoin: len(run.OutcomeJoins)}
}

// TestREC_AnEventOfAnotherSessionIsSkipped (STORE-5): an after_hit, a
// then_check, a unitbrief_miss and an outcome_join are read only where they
// are the run's own: the line carries a seq and its session id names the
// run's directory, as every line AppendRecord wrote does. A line in the
// store's own form that names another session, or carries no seq, is
// counted Skipped and files nothing, so a passed outcome_join or a met
// then_check copied in from another run decides nothing here. Premise: each
// kind's own record reads back with nothing skipped. Break: file the record
// whatever its header says.
func TestREC_AnEventOfAnotherSessionIsSkipped(t *testing.T) {
	for kind, rec := range ownEventRecords("s1") {
		t.Run(kind, func(t *testing.T) {
			st, err := Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err := st.AppendRecord("s1", rec); err != nil {
				t.Fatal(err)
			}
			run, err := st.ReadRun("s1")
			if err != nil || run.Skipped != 0 || ownEventCounts(run)[kind] != 1 {
				t.Fatalf("premise: the run's own %s reads %d, skipped %d, %v; want one and none skipped", kind, ownEventCounts(run)[kind], run.Skipped, err)
			}
			own := recordLines(t, st, "s1")[0]
			foreign := strings.Replace(own, `"session_id":"s1"`, `"session_id":"s2"`, 1)
			noSeq := strings.Replace(own, `"seq":1,`, `"seq":null,`, 1)
			if foreign == own || noSeq == own {
				t.Fatalf("premise: the line %s holds no session id or seq to change", own)
			}
			path := filepath.Join(st.RunDir("s1"), FileRecords)
			appendRaw(t, path, []byte(foreign+"\n"+noSeq+"\n"))
			for name, read := range map[string]func() (*Run, error){
				"ReadRun":           func() (*Run, error) { return st.ReadRun("s1") },
				"ReadRunConsistent": func() (*Run, error) { return st.ReadRunConsistent("s1", 0) },
			} {
				run, err := read()
				if err != nil {
					t.Fatal(err)
				}
				if got := ownEventCounts(run)[kind]; got != 1 || run.Skipped != 2 {
					t.Errorf("%s: %d %s records and %d skipped, want the run's own one and the two others skipped", name, got, kind, run.Skipped)
				}
			}
		})
	}
}

// TestREC_AnEventUnderADigestedDirectoryIsItsRuns: a session id that is no
// plain path element has a digest for its run directory, and its records
// carry the id itself. They are the run's own all the same: the check is by
// the directory the id names (segment), not by the id's bytes.
func TestREC_AnEventUnderADigestedDirectoryIsItsRuns(t *testing.T) {
	const session = "../not a path element"
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range ownEventRecords(session) {
		if err := st.AppendRecord(session, rec); err != nil {
			t.Fatal(err)
		}
	}
	run, err := st.ReadRun(session)
	if err != nil || run.Dir == session || run.Skipped != 0 {
		t.Fatalf("read dir %q, skipped %d, %v; want a digested directory and none skipped", run.Dir, run.Skipped, err)
	}
	for kind, n := range ownEventCounts(run) {
		if n != 1 {
			t.Errorf("%d %s records, want one", n, kind)
		}
	}
}
