package learn

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/steer"
)

// TestLW1_GivenGraphReadsTheDeliveredLinesAndJudgeLabelsThem (card
// LABEL-WRITER1): a delivered task-preflight graph line gives each knowledge
// record with the paths its lines named, its own line's and each code line
// it applies to, as the line holds them (the digest at v4, the path at v5);
// a withheld line gives nothing; a session that wrote one of those paths
// confirms the record, one that wrote others refutes it, one that wrote
// none leaves it unresolved, and the row's basis says which.
func TestLW1_GivenGraphReadsTheDeliveredLinesAndJudgeLabelsThem(t *testing.T) {
	line := func(state string) []byte {
		return []byte(`{"pattern":"task-preflight","state":"` + state + `","delivery":"delivered","key":"graph","suppressed_by":"","after_seq":3,"slots":{"rev":"C1",` +
			`"line1":{"kind":"code","id":"","digest":"d-db","lessons":["les:INC-212"]},` +
			`"line2":{"kind":"lesson","id":"les:INC-212","digest":"d-purge","lessons":[]},` +
			`"line3":{"kind":"decision","id":"dec:ADR-0007","digest":"","lessons":[]},` +
			`"line4":{"kind":"table","id":"","digest":"","lessons":["les:INC-212"]}}}`)
	}
	v5 := []byte(`{"pattern":"task-preflight","state":"delivered","delivery":"delivered","key":"graph","suppressed_by":"","after_seq":3,"slots":{"rev":"C1",` +
		`"line1":{"kind":"lesson","id":"les:INC-212","digest":"","path":"../acme-ops/jobs/purge_sessions.py","lessons":[]}}}`)
	given := GivenGraph([][]byte{line("delivered"), line("suppressed"), []byte(`{"pattern":"learned-fact","state":"delivered","key":"k"}`), v5})
	if len(given) != 2 || given[0].ID != "les:INC-212" || strings.Join(given[0].Paths, ",") != "d-db,d-purge,../acme-ops/jobs/purge_sessions.py" ||
		given[1].ID != "dec:ADR-0007" || len(given[1].Paths) != 0 {
		t.Fatalf("given = %+v", given)
	}
	for _, c := range []struct {
		w     Written
		g     Given
		want  steer.Label
		basis string
	}{
		{Written{Keys: map[string]int64{"d-purge": 4, "d-x": 4}, Paths: map[string]int64{"purge.py": 4, "x.py": 4}}, given[0], steer.LabelConfirmed, "wrote a path the record's line named"},
		{Written{Keys: map[string]int64{"d-x": 4, "x.py": 4, "d-y": 5, "y.py": 5}, Paths: map[string]int64{"x.py": 4, "y.py": 5}}, given[0], steer.LabelRefuted, "wrote 2 path(s) after the record was given and none"},
		{Written{Keys: map[string]int64{}, Paths: map[string]int64{}}, given[0], steer.LabelUnresolved, "wrote no file"},
		{Written{Keys: map[string]int64{"d-x": 4}, Paths: map[string]int64{"x.py": 4}}, given[1], steer.LabelUnresolved, "named no path"},
	} {
		if got, basis := Judge(c.g, c.w); got != c.want || !strings.Contains(basis, c.basis) {
			t.Errorf("Judge(%s, %v) = %s %q, want %s containing %q", c.g.ID, c.w, got, basis, c.want, c.basis)
		}
	}
	if FoldID("les:INC-212") != "les:inc-212" || !idForm(FoldID("les:INC-212")) || idForm("les:INC-212") {
		t.Error("a graph id is folded to the ledger's charset at the door")
	}
}

// TestLW1_AHeldOutLineGivesNothing: a label judges what the agent was told,
// so only a task-preflight line whose delivery is delivered gives its
// records. A line the holdout arm withheld is written in state delivered
// with delivery holdout and reached neither side; a flag_only line reached
// the user alone; a line with a null or no delivery says nothing of the
// agent seeing it. Each gives nothing.
func TestLW1_AHeldOutLineGivesNothing(t *testing.T) {
	line := func(delivery string) []byte {
		return []byte(`{"pattern":"task-preflight","state":"delivered"` + delivery + `,"key":"graph","suppressed_by":null,"after_seq":7,"slots":{"rev":"C1",` +
			`"line1":{"kind":"lesson","id":"les:INC-212","digest":"","path":"jobs/purge.py","lessons":[]}}}`)
	}
	for _, c := range []struct {
		delivery string
		want     int
	}{
		{`,"delivery":"delivered"`, 1},
		{`,"delivery":"holdout"`, 0},
		{`,"delivery":"flag_only"`, 0},
		{`,"delivery":null`, 0},
		{``, 0},
	} {
		if got := GivenGraph([][]byte{line(c.delivery)}); len(got) != c.want {
			t.Errorf("delivery %q: given = %+v, want %d record(s)", c.delivery, got, c.want)
		}
	}
}

// TestLW1_AWriteBeforeTheLineConfirmsNothing: a record is given at its
// earliest line's after_seq, the last record seq that line's decision saw,
// and a line with none gives nothing. Judge counts only writes with a
// greater seq: a write of the named path at or before it neither confirms
// nor counts toward a refutation, one after it confirms.
func TestLW1_AWriteBeforeTheLineConfirmsNothing(t *testing.T) {
	line := func(afterSeq string) []byte {
		return []byte(`{"pattern":"task-preflight","state":"delivered","delivery":"delivered","key":"graph","suppressed_by":null` + afterSeq + `,"slots":{"rev":"C1",` +
			`"line1":{"kind":"lesson","id":"les:INC-212","digest":"","path":"jobs/purge.py","lessons":[]}}}`)
	}
	given := GivenGraph([][]byte{line(`,"after_seq":9`), line(`,"after_seq":4`), line(`,"after_seq":12`)})
	if len(given) != 1 || given[0].AfterSeq != 4 {
		t.Fatalf("given = %+v, want les:INC-212 given at seq 4", given)
	}
	for _, at := range []string{``, `,"after_seq":null`, `,"after_seq":"4"`, `,"after_seq":-1`, `,"after_seq":4.5`} {
		if got := GivenGraph([][]byte{line(at)}); len(got) != 0 {
			t.Errorf("after_seq %q: given = %+v, want none", at, got)
		}
	}
	g := Given{ID: "les:INC-212", Paths: []string{"jobs/purge.py"}, AfterSeq: 10}
	written := func(seqs map[string]int64) Written {
		return Written{Keys: seqs, Paths: seqs}
	}
	for _, c := range []struct {
		w     Written
		want  steer.Label
		basis string
	}{
		{written(map[string]int64{"jobs/purge.py": 5}), steer.LabelUnresolved, "wrote no file after"},
		{written(map[string]int64{"jobs/purge.py": 10}), steer.LabelUnresolved, "wrote no file after"},
		{written(map[string]int64{"jobs/purge.py": 5, "other.py": 12}), steer.LabelRefuted, "wrote 1 path(s) after"},
		{written(map[string]int64{"jobs/purge.py": 11, "other.py": 3}), steer.LabelConfirmed, "a path the record's line named"},
	} {
		if got, basis := Judge(g, c.w); got != c.want || !strings.Contains(basis, c.basis) {
			t.Errorf("Judge(after 10, %v) = %s %q, want %s containing %q", c.w.Keys, got, basis, c.want, c.basis)
		}
	}
}

// TestLW1_ALeaveUnchangedRecordIsJudgedByWhatWasLeft (VISION.md, "a
// lesson-labeling defect"): a record that says to leave paths unchanged is
// followed by writing none of them, so a session that wrote other files
// after it was given and none of those confirms it and is never refuted,
// and one that wrote a path it names, or one a pattern of it covers,
// refutes it. A write under a unit the record applies to decides neither
// way. Without the mark the same writes are judged as a record to change.
func TestLW1_ALeaveUnchangedRecordIsJudgedByWhatWasLeft(t *testing.T) {
	leave := Given{ID: "dec:D1", Paths: []string{"keep/p.go", "d-keep"}, AfterSeq: 10, Leave: true,
		Patterns: []string{"keep/*.go", "/cmd/a.go"}, Units: []string{"/internal/verify"}}
	written := func(seqs map[string]int64) Written {
		return Written{Keys: seqs, Paths: seqs, Root: seqs}
	}
	for _, c := range []struct {
		name  string
		g     Given
		w     Written
		want  steer.Label
		basis string
	}{
		{"obeyed: other files written after it", leave, written(map[string]int64{"other.py": 12, "x/y.go": 13}), steer.LabelConfirmed, "wrote 2 path(s) after the record was given and none the record says to leave unchanged"},
		{"the named path written only before it", leave, written(map[string]int64{"keep/p.go": 5, "other.py": 12}), steer.LabelConfirmed, "wrote 1 path(s) after"},
		{"a covered path written only before it", leave, written(map[string]int64{"keep/q.go": 10, "other.py": 12}), steer.LabelConfirmed, "wrote 1 path(s) after"},
		{"the named path written after it", leave, written(map[string]int64{"keep/p.go": 11, "other.py": 12}), steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
		{"the named path's digest written after it", leave, Written{Keys: map[string]int64{"d-keep": 11}, Paths: map[string]int64{"x": 11}}, steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
		{"a path a pattern covers written after it", leave, written(map[string]int64{"keep/q.go": 11}), steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
		{"a file the record applies to written after it", leave, written(map[string]int64{"cmd/a.go": 11}), steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
		{"a path under a unit of it written after it", leave, written(map[string]int64{"internal/verify/claims.go": 11, "other.py": 12}), steer.LabelUnresolved, "wrote under a unit the record applies to"},
		{"under a unit only before it", leave, written(map[string]int64{"internal/verify/claims.go": 10, "other.py": 12}), steer.LabelConfirmed, "wrote 1 path(s) after"},
		{"under a unit, and a covered path too", leave, written(map[string]int64{"internal/verify/claims.go": 11, "keep/q.go": 12}), steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
		{"nothing written after it", leave, written(map[string]int64{"keep/p.go": 5, "other.py": 10}), steer.LabelUnresolved, "wrote no file after"},
		{"a record that names nothing to leave", Given{ID: "dec:D2", AfterSeq: 10, Leave: true}, written(map[string]int64{"other.py": 12}), steer.LabelUnresolved, "names no path to leave unchanged"},
		{"a pattern alone is something to leave", Given{ID: "dec:D3", AfterSeq: 10, Leave: true, Patterns: []string{"keep/*.go"}}, written(map[string]int64{"other.py": 12}), steer.LabelConfirmed, "none the record says to leave unchanged"},
		{"a unit alone is something to leave", Given{ID: "dec:D4", AfterSeq: 10, Leave: true, Units: []string{"/internal/verify"}}, written(map[string]int64{"other.py": 12}), steer.LabelConfirmed, "none the record says to leave unchanged"},
		{"a named path alone is something to leave", Given{ID: "dec:D5", AfterSeq: 10, Leave: true, Paths: []string{"keep/p.go"}}, written(map[string]int64{"other.py": 12}), steer.LabelConfirmed, "none the record says to leave unchanged"},
		{"a path outside the root is under no pattern", leave, Written{Keys: map[string]int64{"../scratch/keep/q.go": 12}, Paths: map[string]int64{"../scratch/keep/q.go": 12}, Root: map[string]int64{}}, steer.LabelConfirmed, "wrote 1 path(s) after"},
	} {
		got, basis := Judge(c.g, c.w)
		if got != c.want || !strings.Contains(basis, c.basis) {
			t.Errorf("%s: %s %q, want %s containing %q", c.name, got, basis, c.want, c.basis)
		}
	}
	// The mark is what turns the rule: the same writes on the same record
	// without it are judged as a record to change, as before.
	change := leave
	change.Leave = false
	if got, _ := Judge(change, written(map[string]int64{"other.py": 12})); got != steer.LabelRefuted {
		t.Errorf("a record to change, other files written: %s, want refuted", got)
	}
	if got, _ := Judge(change, written(map[string]int64{"keep/p.go": 11})); got != steer.LabelConfirmed {
		t.Errorf("a record to change, its path written: %s, want confirmed", got)
	}
	if got, _ := Judge(change, written(map[string]int64{"keep/q.go": 11})); got != steer.LabelRefuted {
		t.Errorf("a record to change is judged on its lines' paths alone, not on a pattern: %s, want refuted", got)
	}
}

// TestLW1_TheLedgerKeepsWhichSessionLabeledAndTheLastRow: after two rows,
// Labeled answers by lesson and session, Last is the later row with its
// basis, and both survive a reopen from the files.
func TestLW1_TheLedgerKeepsWhichSessionLabeledAndTheLastRow(t *testing.T) {
	root, now := t.TempDir(), time.UnixMilli(1_700_000_000_000)
	l, err := Open(root, "p", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := l.Import(strings.NewReader(`{"schema":"lessons/1","lessons":[{"id":"les:inc-212","text":"the purge predicate changes too"}]}`), now, ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Approve("les:inc-212", now); err != nil {
		t.Fatal(err)
	}
	for _, lb := range []Label{
		{LessonID: "les:inc-212", SessionID: "s1", AtUnixMS: 1, Label: steer.LabelRefuted, Basis: "the session wrote 2 path(s) and none the record's lines named"},
		{LessonID: "les:inc-212", SessionID: "s2", AtUnixMS: 2, Label: steer.LabelConfirmed, Basis: "the session wrote a path the record's line named"},
	} {
		if err := l.AppendLabel(lb); err != nil {
			t.Fatal(err)
		}
	}
	check := func(l *Ledger, when string) {
		t.Helper()
		last, ok := l.Last("les:inc-212")
		if !l.Labeled("les:inc-212", "s1") || !l.Labeled("les:inc-212", "s2") || l.Labeled("les:inc-212", "s3") || l.Labeled("other", "s1") ||
			!ok || last.SessionID != "s2" || last.Label != steer.LabelConfirmed || !strings.HasPrefix(last.Basis, "the session wrote a path") {
			t.Errorf("%s: labeled s1 %v s2 %v s3 %v; last %+v %v", when, l.Labeled("les:inc-212", "s1"), l.Labeled("les:inc-212", "s2"), l.Labeled("les:inc-212", "s3"), last, ok)
		}
		if _, ok := l.Last("other"); ok {
			t.Errorf("%s: an unlabeled lesson has a last row", when)
		}
	}
	check(l, "in memory")
	re, err := Open(root, "p", now)
	if err != nil || re.Quarantined {
		t.Fatalf("reopen: %v quarantined %v", err, re.Quarantined)
	}
	check(re, "reopened")
}

// TestLC2_OfProjectKeepsTheLinesThatNameTheProject: a steer line names its
// project (steer.Line.Project, the key every layer shares). OfProject keeps
// the lines of one project, in order, read from lines the writer's own type
// made: not a line of a project whose path only starts the same, not a line
// with no project, and not a line that is no JSON object.
func TestLC2_OfProjectKeepsTheLinesThatNameTheProject(t *testing.T) {
	line := func(id, project string) []byte {
		b, err := json.Marshal(steer.Line{Type: "steer", ID: id, Project: project})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	lines := [][]byte{line("a", "/w/app"), line("b", "/w/app2"), line("c", ""), []byte(`{"project":`), []byte(`{"project":7}`), line("d", "/w/app")}
	var got []string
	for _, b := range OfProject(lines, "/w/app") {
		var ln steer.Line
		if json.Unmarshal(b, &ln) != nil {
			ln.ID = "(a line that does not read)"
		}
		got = append(got, ln.ID)
	}
	if want := []string{"a", "d"}; !slices.Equal(got, want) {
		t.Errorf("OfProject kept the lines %q, want %q", got, want)
	}
	if got := OfProject(lines, ""); len(got) != 0 {
		t.Errorf("no project named: %d lines kept, want none", len(got))
	}
}
