package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/shape"
	"github.com/altrace-dev-role/rashomon/internal/spec"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// TestLW1_WrittenPathsKeepsEachPathsLastWriteSeq: the writes learn label
// judges carry each path's last write seq, under the path and its keyed
// digest, so a path written before a record was given and again after it
// confirms, and one written only before it counts for nothing.
func TestLW1_WrittenPathsKeepsEachPathsLastWriteSeq(t *testing.T) {
	key := []byte("k")
	cwd := "/repo"
	write := func(seq int64, path string) store.Declaration {
		return store.Declaration{Seq: seq, ToolName: "Write", Shape: shape.Shape{VerbClass: shape.VerbWrite},
			DeclarationV5: store.DeclarationV5{FilePath: &path, CWD: &cwd}}
	}
	w := writtenPaths(key, nil, []store.Declaration{write(3, "jobs/purge.py"), write(4, "/repo/other.py"), write(12, "jobs/purge.py")})
	if w.Keys["jobs/purge.py"] != 12 || w.Keys[intent.PathDigest(key, "jobs/purge.py")] != 12 || w.Keys["other.py"] != 4 ||
		w.Paths["jobs/purge.py"] != 12 || w.Paths["other.py"] != 4 || len(w.Paths) != 2 || len(w.Root) != 0 {
		t.Fatalf("written = %+v", w)
	}
	g := learn.Given{ID: "les:inc-212", Paths: []string{"jobs/purge.py"}, AfterSeq: 10}
	if label, basis := learn.Judge(g, w); label != "confirmed" {
		t.Errorf("a write after the record was given: %s (%s)", label, basis)
	}
	g.Paths = []string{"other.py"}
	if label, basis := learn.Judge(g, w); label != "refuted" {
		t.Errorf("the named path written only before the record was given: %s (%s)", label, basis)
	}
}

// leaveSession is a session at record scope v5 in a repository whose
// decision D1 says to leave keep/*.go unchanged and applies to keep/p.go,
// indexed and trusted as a person's steps leave it, after the real prompt
// entry gave the agent D1's line, with the ledger holding a lesson under
// D1's id so its label has a row to land in.
func leaveSession(t *testing.T) *planSession {
	t.Helper()
	s := ubPostSession(t, store.RecordScopeV5)
	s.project = cfProject(t)
	row := kindDecisionRow(spec.PredicatePathsUntouched, "keep/*.go", string(graph.GlobalID(planRID, graph.FileID(cfKeep))))
	if _, err := knowledge.WriteFile(s.project, "d", []knowledge.Row{*row}); err != nil {
		t.Fatal(err)
	}
	indexRows(t, s.project, []knowledge.Row{*row})
	trustIndexed(t, s.root, s.project)
	if out := s.prompt(kindFixKeep); !strings.Contains(out, "decision D1 applies to '"+cfKeep+"'") {
		t.Fatalf("the prompt gave the agent no line of D1:\n%s", out)
	}
	t.Chdir(s.project)
	lessons := filepath.Join(t.TempDir(), "lessons.json")
	if err := os.WriteFile(lessons, []byte(`{"schema":"lessons/1","lessons":[{"id":"dec:d1","text":"keep stays as it is"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cmdLearn([]string{"import", lessons}, new(bytes.Buffer)); err != nil {
		t.Fatal(err)
	}
	return s
}

// labelOf runs `rashomon learn label` on the session from the project's
// directory, as a terminal does, and returns what it printed and the row
// the ledger holds for dec:d1, as a fresh reader finds it.
func (s *planSession) labelOf() (string, learn.Label, bool) {
	s.t.Helper()
	var out bytes.Buffer
	if err := cmdLearn([]string{"label", benchSessionID}, &out); err != nil {
		s.t.Fatalf("learn label: %v\n%s", err, out.String())
	}
	l, err := learn.OpenReadOnly(s.root, strings.TrimSuffix(baseline.FileName(baseline.Key(s.project)), baseline.FileExt))
	if err != nil || l.Quarantined {
		s.t.Fatalf("the ledger after learn label: %v, quarantined %v", err, l != nil && l.Quarantined)
	}
	last, ok := l.Last("dec:d1")
	return out.String(), last, ok
}

// TestLW1_LearnLabelDoesNotRefuteAnObeyedLeaveUnchangedRecord (VISION.md,
// "a lesson-labeling defect"; lanes 6 and 7, 2026-12-22): the agent is
// given a decision that says to leave keep/*.go unchanged, by the real
// prompt entry. A session that then edits another file obeyed it, and
// `rashomon learn label` says confirmed, where it said refuted; one that
// edits the file the decision applies to, or another file its pattern
// covers, is refuted, where the first was said confirmed.
func TestLW1_LearnLabelDoesNotRefuteAnObeyedLeaveUnchangedRecord(t *testing.T) {
	for _, c := range []struct {
		name, rel, body string
		want            steer.Label
		basis           string
	}{
		{"obeyed: another file is edited", cfGraph, kindGraphFunc, steer.LabelConfirmed, "none the record says to leave unchanged"},
		{"the file it applies to is edited", cfKeep, kindKeepEdit, steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
		{"another file its pattern covers is written", "keep/q.go", "package keep\n", steer.LabelRefuted, "wrote a path the record says to leave unchanged"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := leaveSession(t)
			s.declareLand("toolu_w1", c.rel, c.body)
			out, last, ok := s.labelOf()
			if !ok || last.Label != c.want || !strings.Contains(last.Basis, c.basis) {
				t.Errorf("label %q (%v) basis %q, want %s containing %q\n%s", last.Label, ok, last.Basis, c.want, c.basis, out)
			}
		})
	}
}

// TestLW1_AWrittenPathIsReadUnderEitherFormOfTheRoot: a session's cwd is
// often the repository's root with its links resolved (/private/tmp for
// /tmp), and the index may be found under the other form. The rows hold the
// root in both, so a written path is read relative to the repository
// whichever form it was written under, and a path outside it under neither.
func TestLW1_AWrittenPathIsReadUnderEitherFormOfTheRoot(t *testing.T) {
	project := cfProject(t)
	row := kindDecisionRow(spec.PredicatePathsUntouched, "keep/*.go", string(graph.GlobalID(planRID, graph.FileID(cfKeep))))
	if _, err := knowledge.WriteFile(project, "d", []knowledge.Row{*row}); err != nil {
		t.Fatal(err)
	}
	indexRows(t, project, []knowledge.Row{*row})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(project, link); err != nil {
		t.Skipf("no link can be made here: %v", err)
	}
	lr, err := readLeaveRows(link)
	if err != nil || len(lr.byID) != 1 {
		t.Fatalf("the rows read through the link: %d row(s), %v; want the one decision", len(lr.byID), err)
	}
	// The row's file is this repository's: a target is read against the id
	// in the index's header, so the row leaves the file it applies to as
	// well as what its pattern covers.
	for id, l := range lr.byID {
		if want := []string{"keep/*.go", "/" + cfKeep}; !slices.Equal(l.Patterns, want) {
			t.Errorf("%s leaves %q, want %q: its pattern and the file it applies to", id, l.Patterns, want)
		}
	}
	for _, root := range []string{link, project} {
		if rel, ok := underRoot(lr.roots, filepath.Join(root, "keep", "q.go")); !ok || rel != "keep/q.go" {
			t.Errorf("a path written under %s: %q (%v), want keep/q.go", root, rel, ok)
		}
	}
	if rel, ok := underRoot(lr.roots, filepath.Join(filepath.Dir(link), "elsewhere", "q.go")); ok {
		t.Errorf("a path outside the repository was read as %q", rel)
	}
}

// TestLW1_LearnLabelLabelsNoGraphRecordWithoutItsRows: which way a record
// is followed is read from its row, so where the repository's rows do not
// read, or no index is there to read them by, no graph record is labeled,
// the line says why, and the run after they read again labels it. A row
// written then would be the change rule's guess, and the session is labeled
// once.
func TestLW1_LearnLabelLabelsNoGraphRecordWithoutItsRows(t *testing.T) {
	s := leaveSession(t)
	s.declareLand("toolu_w1", cfGraph, kindGraphFunc)
	// No index at or above the working directory: there is nothing to read
	// the rows by, and the line says that, not what a read of no path says.
	index := filepath.Join(s.project, filepath.FromSlash(graph.GraphFile))
	if err := os.Rename(index, index+".away"); err != nil {
		t.Fatalf("premise: the index is not at %s: %v", index, err)
	}
	if out, last, ok := s.labelOf(); ok || !strings.Contains(out, "no graph record labeled: "+errNoIndexToLabelBy.Error()) {
		t.Errorf("no index: a row %+v (%v) was written, or the line does not say there is no index\n%s", last, ok, out)
	}
	if err := os.Rename(index+".away", index); err != nil {
		t.Fatal(err)
	}
	rows := filepath.Join(s.project, filepath.FromSlash(knowledge.Dir), "d.json")
	good, err := os.ReadFile(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rows, []byte(`{"schema":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, last, ok := s.labelOf(); ok || !strings.Contains(out, "no graph record labeled") {
		t.Errorf("rows that do not read: a row %+v (%v) was written\n%s", last, ok, out)
	}
	if err := os.WriteFile(rows, good, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, last, ok := s.labelOf(); !ok || last.Label != steer.LabelConfirmed {
		t.Errorf("rows that read again: label %q (%v), want confirmed\n%s", last.Label, ok, out)
	}
}
