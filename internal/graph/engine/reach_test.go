package engine

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
)

// TestGR1_OutOfReachCodeRanksAboveWhatTheAgentCanRead (card GRAPH-REACH1):
// from services/auth, the purge job in jobs/ lies outside the working
// directory, so it gains ReachBonus among the candidates; from the index
// root nothing is outside and nothing gains.
// On the role lines (W-M1.12) the clause orders the consumers of one path
// role: production code leads a test wherever the agent stands (BR-RANK1),
// so from jobs/ too the first consumer line names the purge job, and not the
// test file the agent cannot open by name.
// No lesson or decision is in the store: the first clause of the product
// statement tested alone.
// No unit rule applies here: the shipped one (W-M1.40) withholds a unit
// the request does not name.
func TestGR1_OutOfReachCodeRanksAboveWhatTheAgentCanRead(t *testing.T) {
	sp := graphtest.New(t)
	g, rev := sp.Store, graph.RevCommit(graphtest.Commit)
	prompt := "make session expiry respect the org-level timeout override."
	from := func(dir string) func(string) string {
		return func(p string) string {
			r, err := filepath.Rel(dir, p)
			if err != nil {
				t.Fatal(err)
			}
			return filepath.ToSlash(r)
		}
	}
	cwd := Build(g, rev, prompt, Options{IDF: true, Rel: from("services/auth"), unitRule: noUnitRule})
	root := Build(g, rev, prompt, Options{IDF: true, unitRule: noUnitRule})
	t.Logf("from services/auth:\n%s\nbrief:\n%s", cwd.Explain(), cwd.Text())
	t.Logf("from the root:\n%s\nbrief:\n%s", root.Explain(), root.Text())
	const purge, sessions = graph.ID("file:jobs/purge_sessions.py"), graph.ID("file:services/auth/auth/sessions.py")
	find := func(b Brief, id graph.ID) Candidate {
		for _, c := range b.Candidates {
			if c.ID == id {
				return c
			}
		}
		t.Fatalf("%s is not a candidate", id)
		return Candidate{}
	}
	// scored is whether c's score is its base, its share of the best lexical
	// score and its bonuses, reach among them or not, at its role's weight.
	scored := func(b Brief, c Candidate, reach float64) bool {
		best := 0.0
		for _, r := range b.Rows {
			best = max(best, r.Score)
		}
		want := c.Base + LexWeight*c.Lex/best + KnowledgeBonus*float64(min(len(c.Knowledge), 1)) + reach
		return math.Abs(c.Score-want*roleWeight(c.PathRole)) < 1e-9
	}
	if c := find(cwd, purge); !c.Reach || !scored(cwd, c, ReachBonus) {
		t.Errorf("from services/auth %s = %+v, want Reach and %.2f for it", purge, c, ReachBonus)
	}
	if c := find(cwd, sessions); c.Reach || !scored(cwd, c, 0) {
		t.Errorf("from services/auth the cwd's own file %s = %+v, want in reach with no bonus", sessions, c)
	}
	for _, c := range root.Candidates {
		if c.Reach || !scored(root, c, 0) {
			t.Errorf("from the root %s = %+v, want nothing out of reach", c.ID, c)
		}
	}
	// The first consumer line names production code from every directory.
	consumerLine := func(b Brief) string {
		for _, l := range b.Lines[:b.Kept] {
			if l.Role == RoleConsumer {
				return l.Text
			}
		}
		return ""
	}
	cases := []struct{ dir, want string }{
		{"services/auth", "consumer '../../jobs/purge_sessions.py'"},
		{"jobs", "consumer 'purge_sessions.py'"},
		{"tests", "consumer '../jobs/purge_sessions.py'"},
		{"", "consumer 'jobs/purge_sessions.py'"},
	}
	for _, tc := range cases {
		opt := Options{IDF: true, unitRule: noUnitRule}
		if tc.dir != "" {
			opt.Rel = from(tc.dir)
		}
		b := Build(g, rev, prompt, opt)
		if got := consumerLine(b); !strings.HasPrefix(got, tc.want) {
			t.Errorf("from %q the first consumer line is %q, want prefix %q\n%s", tc.dir, got, tc.want, b.Text())
		}
	}
}

// TestGR1_OutsideJudgesEachKindByItsOwnRule: Outside over a store declared
// by hand, from the working directory services/auth.
// A file is outside by its path, a symbol by the file that declares it, a
// table by any symbol that writes or reads it. The jobs file and the
// symbol it declares are outside; the auth file and its symbol are not.
// The sessions table, written by the jobs symbol and read by the auth
// symbol, is outside; the audit table, written and read by the auth
// symbol alone, is not. Each branch has a case of each answer. The fixture
// holds no source file for a reader, so its tables are declared by hand.
func TestGR1_OutsideJudgesEachKindByItsOwnRule(t *testing.T) {
	f := newFx()
	jobs := f.file("jobs", "jobs/purge.py", fxC1)
	auth := f.file("services/auth", "services/auth/auth/sessions.py", fxC1)
	purge := f.sym(jobs, "jobs", "func", "purge.run", fxC1, nil)
	expired := f.sym(auth, "services/auth", "func", "auth.sessions.is_expired", fxC1, nil)
	sessions, audit := graph.TableID("sessions"), graph.TableID("audit")
	for _, id := range []graph.ID{sessions, audit} {
		f.s.AssertNode(graph.Node{ID: id, Kind: "table", Rev: fxC1})
	}
	f.edge(purge, graph.Writes, sessions, fxC1, nil)
	f.edge(expired, graph.Reads, sessions, fxC1, nil)
	f.edge(expired, graph.Writes, audit, fxC1, nil)
	f.edge(expired, graph.Reads, audit, fxC1, nil)
	outside := Outside(f.s, fxC1, func(p string) string {
		r, err := filepath.Rel("services/auth", p)
		if err != nil {
			t.Fatal(err)
		}
		return filepath.ToSlash(r)
	})
	for _, tc := range []struct {
		id   graph.ID
		want bool
	}{
		{jobs, true},
		{auth, false},
		{purge, true},
		{expired, false},
		{sessions, true},
		{audit, false},
	} {
		if got := outside(tc.id); got != tc.want {
			t.Errorf("Outside(%s) = %v, want %v", tc.id, got, tc.want)
		}
	}
}

// TestCRIT2_OutsideEndsOnALoop: an index from a clone may hold a symbol that
// declares itself, or two that declare each other, and a hook that asks
// about one ends instead of overflowing its stack. What a loop hides from a
// table's other end is still found, and a question asked twice has one
// answer. Break: drop visited, and the test binary dies; keep it from one
// question to the next, and the second answer differs.
func TestCRIT2_OutsideEndsOnALoop(t *testing.T) {
	f := newFx()
	loop, left, right := fxSym("a", "func", "a.loop"), fxSym("a", "func", "a.left"), fxSym("a", "func", "a.right")
	f.edge(loop, graph.Declares, loop, fxC1, nil)
	f.edge(left, graph.Declares, right, fxC1, nil)
	f.edge(right, graph.Declares, left, fxC1, nil)
	jobs := f.file("jobs", "../jobs/purge.py", fxC1)
	purge := f.sym(jobs, "jobs", "func", "purge.run", fxC1, nil)
	table := graph.TableID("sessions")
	f.edge(loop, graph.Reads, table, fxC1, nil)
	f.edge(purge, graph.Writes, table, fxC1, nil)
	outside := Outside(f.s, fxC1, func(p string) string { return p })
	for range 2 {
		for id, want := range map[graph.ID]bool{loop: false, left: false, right: false, purge: true, table: true} {
			if got := outside(id); got != want {
				t.Errorf("Outside(%s) = %v, want %v", id, got, want)
			}
		}
	}
}
