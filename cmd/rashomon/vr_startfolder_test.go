package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/verify"
)

// Row T33 (ruling 96; the table's words, history none): one record with an
// edit and a test run in each of two repositories, judged twice, once with the
// session started in the first repository and once with it started in the
// second. One repository passes and the other fails. For each repository the
// state, the reason and the evidence call of every gate row with that root are
// equal from both sides, and so is the stored flag; each side's end line gives
// the same outcome for each repository, in the home wording on one side and by
// name on the other; both lines are logged whole (ruling 96).
//
// The two judgings are built on two fixtures from identical calls, one after
// the other, never on one store: a Stop writes the project index, and a second
// reading on the same store would not be the second side of anything. The
// payload of every call names the repository the session started in, as a real
// session does, and the Stop reads that folder.
//
// A gate row's root is read as the checkpoint keeps it (verify.Cut and
// CheckpointGate.RootIn), because the snapshot's own root field is not
// exported. A row is compared when it has an evidence call, that is a last
// run. A gate with no run is the Stop's own project's and so belongs to one
// side by construction: it is logged with every row and not compared. That
// scoping is this file's reading of the table's words, not the table's.

const (
	vrT33First  = "first-repo"
	vrT33Second = "second-repo"
)

// vrT33Other is the other repository's name.
func vrT33Other(name string) string {
	if name == vrT33First {
		return vrT33Second
	}
	return vrT33First
}

// vrT33Row is one gate row that has an evidence call, as the checkpoint keeps
// it.
type vrT33Row struct {
	Kind   string
	State  verify.State
	Reason verify.Reason
	Run    int64
}

// vrT33Rows is rows as one line, "none" for no row.
func vrT33Rows(rows []vrT33Row) string {
	if len(rows) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(rows))
	for _, r := range rows {
		parts = append(parts, fmt.Sprintf("%s %s %s call-seq %d", r.Kind, r.State, r.Reason, r.Run))
	}
	return strings.Join(parts, "; ")
}

// vrT33Side is one judging of the record.
type vrT33Side struct {
	started string                // the repository the session started in
	line    string                // the end line, whole
	flag    bool                  // the stored green flag
	rows    map[string][]vrT33Row // gate rows with an evidence call, by repository
}

// vrT33Judge builds the record on its own fixture, with the session started in
// the repository named started, and judges it once.
func vrT33Judge(t *testing.T, started string) vrT33Side {
	t.Helper()
	x := newVR(t)
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	roots := map[string]string{}
	for _, name := range []string{vrT33First, vrT33Second} {
		root := filepath.Join(base, name)
		if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		vrPython(t, root)
		roots[name] = root
	}
	x.cwd, x.sibling = roots[started], roots[vrT33Other(started)]
	// The same calls whichever repository the session started in: an edit and
	// a pytest run, its exit status hidden by a pipe, in the first repository
	// (passes), then the same two calls in the second (fails).
	for _, c := range []struct {
		name   string
		output string
	}{{vrT33First, vrPass}, {vrT33Second, vrFail}} {
		x.edit("s", filepath.Join(roots[c.name], "app", "core.py"))
		x.bash("s", "cd "+roots[c.name]+" && python -m pytest tests -q | tail -5", c.output)
	}
	v, line := x.stop("s")
	x.show("s", v, line)
	cp := verify.Cut(v.Snap, x.now)
	if cp.GatesOmitted != 0 {
		t.Fatalf("arrangement: the checkpoint cut %d gate rows, so a row of a repository could be missing", cp.GatesOmitted)
	}
	side := vrT33Side{started: started, line: line, flag: v.Snap.RecordGreen, rows: map[string][]vrT33Row{}}
	for _, g := range cp.Gates {
		root := g.RootIn(cp.ProjectRoot)
		name, where := "", "(every write)"
		if root != "" {
			where = "(other root) " + filepath.Base(root)
		}
		for n, r := range roots {
			if r == root {
				name, where = n, n
			}
		}
		seq := "-"
		if g.LastRunSeq != nil {
			seq = fmt.Sprint(*g.LastRunSeq)
		}
		t.Logf("started in %s: gate %s kind=%s state=%s reason=%s last_run_seq=%s root=%s", started, g.Gate, g.Kind, g.State, g.Reason, seq, where)
		if name == "" || g.LastRunSeq == nil {
			continue
		}
		side.rows[name] = append(side.rows[name], vrT33Row{Kind: g.Kind, State: g.State, Reason: g.Reason, Run: *g.LastRunSeq})
	}
	for _, rows := range side.rows {
		sort.Slice(rows, func(i, j int) bool { return rows[i].Run < rows[j].Run })
	}
	t.Logf("started in %s: the stored green flag is %t", started, side.flag)
	return side
}

// vrT33Outcome is the outcome the end line states for the repository name:
// passed, failed or not run, or "" where it states none. The line is cut into
// clauses as vrClauseEnd cuts an end line, where the product ends a clause: at
// a semicolon, a bar, a line break or a full stop that ends a sentence. A full
// stop inside the path the product prints, '.../second-repo', ends nothing, so
// the clause that says failed keeps the name of the repository it says it of
// (run 36 measured the reader that cut at every full stop; the two control
// rows of TestVR_T33_ReaderControls hold the cut). A clause that names the
// repository is its own. The home repository, the one the session started in,
// may instead be worded by the clauses that name neither repository, which is
// the table's home wording. A clause with the word failed or exited is a
// failure and outweighs the rest; a clause with the words not run comes next;
// a clause with passed is a pass.
func vrT33Outcome(line, name string, home bool) string {
	other := vrT33Other(name)
	var named, plain []string
	for _, c := range vrClauseEnd.Split(line, -1) {
		switch {
		case strings.Contains(c, name):
			named = append(named, c)
		case home && !strings.Contains(c, other):
			plain = append(plain, c)
		}
	}
	clauses := named
	if len(clauses) == 0 {
		clauses = plain
	}
	out := ""
	for _, c := range clauses {
		switch {
		case strings.Contains(c, "failed") || strings.Contains(c, "exited"):
			return "failed"
		case strings.Contains(c, "not run"):
			out = "not run"
		case strings.Contains(c, "passed") && out == "":
			out = "passed"
		}
	}
	return out
}

// TestVR_T33_ReaderControls feeds vrT33Outcome two constant lines and wants a
// constant outcome from each (ruling 210 item 4, the controls of ruling 138),
// so a reader that cuts the line wrong fails here and is not read as a measure
// of the product. Both lines are the sentence the product printed in run 36
// for the session started in the first repository, with the failing repository
// written two ways: as the abbreviated path the product prints,
// '.../second-repo', and as the bare name. A full stop inside the path ends no
// clause, so both lines read failed for the second repository. A reader that
// cuts at every full stop reads the first line empty, which is what run 36
// measured; the second line is one the old cut and the new cut both read, so
// a cut that ends clauses where it should not fails the second row too.
func TestVR_T33_ReaderControls(t *testing.T) {
	const tail = " after the last edit there (call 10) (read from its output; the pipe hid the exit status).\n            \u2192 rashomon report --session s"
	for _, c := range []struct {
		name string
		line string
		repo string
		home bool
		want string
	}{
		{"a-dotted-path-names-the-failing-repository", "\u203b rashomon: 2 files edited; python -m pytest failed in '.../second-repo'" + tail, vrT33Second, false, "failed"},
		{"a-plain-name-names-the-failing-repository", "\u203b rashomon: 2 files edited; python -m pytest failed in 'second-repo'" + tail, vrT33Second, false, "failed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := vrT33Outcome(c.line, c.repo, c.home); got != c.want {
				t.Errorf("vrT33Outcome(%q, %s, home=%t) = %q, want %q", c.line, c.repo, c.home, got, c.want)
			}
		})
	}
}

// TestVR_T33_TheStartFolderDoesNotChangeTheVerdict: the record of two
// repositories, one passing and one failing, read from both start folders
// (T33, history none). Break: judge a repository's runs by the session's
// start folder, so that a repository other than the home one reads another
// state, reason or evidence call, or the end line words only the home one.
func TestVR_T33_TheStartFolderDoesNotChangeTheVerdict(t *testing.T) {
	a := vrT33Judge(t, vrT33First)
	b := vrT33Judge(t, vrT33Second)
	sides := []vrT33Side{a, b}
	names := []string{vrT33First, vrT33Second}
	t.Logf("the end line with the session started in %s, whole:\n%s", a.started, a.line)
	t.Logf("the end line with the session started in %s, whole:\n%s", b.started, b.line)

	t.Run("one-repository-passes-and-the-other-fails", func(t *testing.T) {
		for _, s := range sides {
			for _, c := range []struct {
				name string
				want verify.State
			}{{vrT33First, verify.Green}, {vrT33Second, verify.Red}} {
				rows := s.rows[c.name]
				if len(rows) == 0 {
					t.Errorf("started in %s: no gate row with an evidence call has root %s", s.started, c.name)
					continue
				}
				for _, r := range rows {
					if r.State != c.want {
						t.Errorf("started in %s: %s reads %s, want %s; its rows: %s", s.started, c.name, r.State, c.want, vrT33Rows(rows))
					}
				}
			}
		}
	})
	t.Run("gate-rows-of-each-repository-are-equal-from-both-sides", func(t *testing.T) {
		for _, name := range names {
			if from, to := vrT33Rows(a.rows[name]), vrT33Rows(b.rows[name]); from != to {
				t.Errorf("%s: started in %s its rows are [%s]; started in %s they are [%s]", name, a.started, from, b.started, to)
			}
		}
	})
	t.Run("stored-flag-is-equal-from-both-sides", func(t *testing.T) {
		if a.flag != b.flag {
			t.Errorf("the stored green flag is %t with the session started in %s and %t started in %s", a.flag, a.started, b.flag, b.started)
		}
	})
	t.Run("each-side-line-gives-an-outcome-for-each-repository", func(t *testing.T) {
		for _, s := range sides {
			for _, name := range names {
				if vrT33Outcome(s.line, name, s.started == name) == "" {
					t.Errorf("started in %s: the end line gives no outcome (passed, failed or not run) for %s; line:\n%s", s.started, name, s.line)
				}
			}
		}
	})
	t.Run("the-outcomes-agree-from-both-sides", func(t *testing.T) {
		for _, name := range names {
			from, to := vrT33Outcome(a.line, name, a.started == name), vrT33Outcome(b.line, name, b.started == name)
			if from != to {
				t.Errorf("%s: the end line reads %q with the session started in %s and %q started in %s", name, from, a.started, to, b.started)
			}
		}
	})
}
