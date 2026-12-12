package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/intent"
	"github.com/altrace-dev-role/rashomon/internal/learn"
	"github.com/altrace-dev-role/rashomon/internal/recap"
	"github.com/altrace-dev-role/rashomon/internal/steer"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

// graphProject writes the engine's specimen under dir with an index
// configuration whose INC-212 record declares a clause and the purge job
// as a file target, and indexes it.
func graphProject(t *testing.T, dir string) {
	t.Helper()
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("..", "..", "internal", "graph", "graphtest", "specimen"))); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{
		"units": []map[string]any{
			{"path": "services/auth", "mod_root": "services/auth", "modules": []string{"auth"}, "lang": "py"},
			{"path": "services/orgs", "mod_root": "services/orgs", "modules": []string{"orgs"}, "lang": "py"},
			{"path": "services/api", "mod_root": "services/api", "modules": []string{"api"}, "lang": "py"},
			{"path": "jobs", "mod_root": "", "modules": []string{"jobs"}, "lang": "py"},
			{"path": "tests", "mod_root": "", "modules": []string{"tests"}, "lang": "py"},
			{"path": "reports", "mod_root": "", "modules": []string{"reports"}, "lang": "py"},
		},
		"service_map": map[string]string{"auth": "services/auth", "orgs": "services/orgs", "api": "services/api"},
		"knowledge": []map[string]any{{
			"id": "les:INC-212", "kind": "lesson", "title": "INC-212 session purge raced the TTL",
			"applies_to": []string{"unit:py:services/auth", "file:jobs/purge_sessions.py"},
			"text":       "INC-212: the nightly purge deletes public.sessions by created_at + SESSION_TTL_SECONDS; any change to session lifetime must change the purge predicate too, or live sessions are deleted (2025-08).",
			"clause":     "the nightly purge deletes public.sessions by created_at + SESSION_TTL_SECONDS, so a session-lifetime change changes the purge predicate too",
			"source":     "incidents/INC-212.md",
		}},
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".rashomon"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".rashomon", "graph.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := graphIndex([]string{dir}, io.Discard); err != nil {
		t.Fatalf("graph index: %v", err)
	}
}

// TestGS5_TheGraphBriefRoutesAsAPreflightFinding (card GRAPH-SLOT1): a
// prompt that names a file under an indexed repository gets the graph
// brief as a task-preflight finding of its own, routed and logged in the
// preflight's one Route call, so the steer line holds its slots and model
// text, the learn loop's delivered set holds the knowledge its lines
// named, and the Stop recap's delivered notes hold its model text; paths
// print relative to the hook's cwd, here two directories under the index
// root and in the unit, which the unit line names '.' (W-M1.38: it was
// refused, and the line dropped). The request names sessions.py, a file
// of services/auth, so the unit is claimed by name and the brief carries
// the consumer outside the unit, the purge job, with INC-212's own line
// (W-M1.40: the shipped rule withholds Task A's unit as written, a claim
// by word coverage on a unit the request does not name). The explanation
// is on disk under the store's graph directory. INC-212 is trusted first, as
// a person's trust step leaves it: an untrusted lesson is not sent.
func TestGS5_TheGraphBriefRoutesAsAPreflightFinding(t *testing.T) {
	e := newLessonEnv(t)
	root := e.cwd
	graphProject(t, root)
	trustIndexed(t, e.root, root)
	e.cwd = filepath.Join(root, "services", "auth")
	e.start("s1")
	out := e.prompt("s1", "p1", "make session expiry in sessions.py respect the org-level timeout override.")
	t.Logf("additionalContext:\n%s", out.context)
	if !strings.Contains(out.context, "rashomon record: the code this request touches, read from the repository graph at rev ") {
		t.Fatalf("the prompt's context has no graph brief:\n%s", out.context)
	}
	for _, want := range []string{
		"\nunit '.' (named in the request) is consumed by '../../jobs/purge_sessions.py'",
		"\nconsumer '../../jobs/purge_sessions.py' imports 'auth.sessions', 'auth.conn'; INC-212 applies",
		"\nlesson INC-212 (declared in the repository's .rashomon folder) applies to '../../jobs/purge_sessions.py': failure 'INC-212 session purge raced the TTL'; rule ",
	} {
		if !strings.Contains(out.context, want) {
			t.Errorf("the brief has no line opening\n%s\nin\n%s", want, out.context)
		}
	}
	st, err := store.Open(e.root)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := st.ReadSteer("s1")
	if err != nil {
		t.Fatal(err)
	}
	var line struct {
		Pattern, Key, State, ModelText string `json:"-"`
		P                              string `json:"pattern"`
		K                              string `json:"key"`
		S                              string `json:"state"`
		M                              string `json:"model_text"`
		Slots                          map[string]json.RawMessage
	}
	found := false
	for _, b := range raw {
		if err := json.Unmarshal(b, &line); err != nil {
			t.Fatal(err)
		}
		if line.P == "task-preflight" && line.K == keyGraph {
			found = true
			t.Logf("steer line: state %s, line2 slot %s", line.S, line.Slots["line2"])
			if line.S != "delivered" || !strings.HasPrefix(line.M, "rashomon record: the code this request touches") {
				t.Errorf("graph line state %q model_text %q", line.S, line.M)
			}
			if line.Slots["rev"] == nil || line.Slots["line1"] == nil {
				t.Errorf("graph line slots %v", line.Slots)
			}
		}
	}
	if !found {
		t.Fatal("no task-preflight line with the graph key")
	}
	if given := learn.Delivered(raw); !given["les:INC-212"] {
		t.Errorf("learn.Delivered = %v, want les:INC-212 given", given)
	}
	notes := recap.DeliveredNotes(raw, "p1")
	seen := false
	for _, n := range notes {
		seen = seen || strings.HasPrefix(string(n.ModelText), "rashomon record: the code this request touches")
	}
	if !seen {
		t.Errorf("recap.DeliveredNotes = %d notes, none the graph brief", len(notes))
	}
	if _, err := os.Stat(filepath.Join(e.root, "graph", "s1-p1.txt")); err != nil {
		t.Errorf("evidence file: %v", err)
	}
}

// TestGS5_TheBriefIsReadForARequestThatNamesNothing (card GRAPH-SLOT1): a
// request with no path and no identifier in it still gets the graph brief
// when the unit rule keeps its unit, so the preflight reads the brief
// before its early return. "auth expiry" is a qualified claim covering its
// whole phrase (the unit's path covers 'auth', one of its names 'expiry'),
// which E5 keeps. The request TestGS5_TheGraphBriefRoutesAsAPreflightFinding
// sends names sessions.py, which passes the early return with or without a
// brief, so it no longer holds this order (W-M1.40).
func TestGS5_TheBriefIsReadForARequestThatNamesNothing(t *testing.T) {
	const prompt = "make auth expiry respect the org-level timeout override."
	if intent.Names([]byte(prompt), false) {
		t.Fatalf("premise: %q names a path or an identifier", prompt)
	}
	e := newLessonEnv(t)
	root := e.cwd
	graphProject(t, root)
	e.cwd = filepath.Join(root, "services", "auth")
	e.start("s1")
	out := e.prompt("s1", "p1", prompt)
	t.Logf("additionalContext:\n%s", out.context)
	if !strings.Contains(out.context, "rashomon record: the code this request touches, read from the repository graph at rev ") {
		t.Fatalf("a request that names nothing, on a unit the rule keeps, has no graph brief:\n%s", out.context)
	}
	if !strings.Contains(out.context, "\nunit '.' ") {
		t.Errorf("the brief has no unit line for services/auth:\n%s", out.context)
	}
}

// TestGraphKnowledgeImport_RowsReachTheIndex (W-M1.6, AC-M1.3): the verb,
// run from a directory under an indexed repository, writes the ledger's
// rows under .rashomon/knowledge/ with applies_to as global ids under the
// index's repository, prints the report, and indexes again, so the graph
// holds the lesson with its clause and its edge to the file the row named.
func TestGraphKnowledgeImport_RowsReachTheIndex(t *testing.T) {
	dir := t.TempDir()
	graphProject(t, dir)
	src := filepath.Join(t.TempDir(), "LEDGER.txt")
	if err := os.WriteFile(src, []byte("id | when | who | what | layer | evidence | catcher | today | gap\n"+
		"B1 | 11-01 | me | changed the session ttl without jobs/purge_sessions.py | purge / DETECT | run 3 | me | no | the nightly purge must change with session lifetime\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(dir, "services", "auth"))
	var out strings.Builder
	if err := cmdGraph([]string{"knowledge", "import", src}, &out); err != nil {
		t.Fatalf("graph knowledge import: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "LEDGER.txt: 1 row(s), 1 with a clause, 0 title only, 0 unparsed; 1 title(s) a brief can carry; applies_to 1 resolved, 0 path(s) not in the index -> ") || !strings.Contains(out.String(), "indexed ") {
		t.Errorf("output = %q", out.String())
	}
	s, h, err := graph.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	rev := graph.RevCommit(h.Rev.Commit)
	n, ok := s.Node("les:B1", rev)
	if !ok || n.Attrs["clause"] != "the nightly purge must change with session lifetime" || n.Tier != graph.Inferred {
		t.Errorf("les:B1 = %+v, %v; want the inferred lesson with its clause", n, ok)
	}
	if e := s.Out("les:B1", rev, graph.AppliesTo); len(e) != 1 || e[0].Dst != "file:jobs/purge_sessions.py" {
		t.Errorf("les:B1 applies_to = %+v; want the purge job", e)
	}
	rows, err := knowledge.ReadDir(dir)
	if err != nil || len(rows) != 1 || len(rows[0].AppliesTo) != 1 || rows[0].AppliesTo[0] != "g:"+h.Repo+"#file:jobs/purge_sessions.py" {
		t.Errorf("knowledge rows = %+v, %v; want one row keyed to this repository", rows, err)
	}
}

// TestGraphKnowledgeImport_AMovedTreeKeysRowsToTheIndexItWrites (W-M1.36):
// a repository with no origin is keyed by its path, so a tree indexed in one
// directory and imported into from another holds a saved graph under the
// old key; the rows are keyed to the repository the verb indexes next, or
// every applies_to names a repository the graph no longer holds and its
// edge is never built.
func TestGraphKnowledgeImport_AMovedTreeKeysRowsToTheIndexItWrites(t *testing.T) {
	base := t.TempDir()
	was, dir := filepath.Join(base, "was"), filepath.Join(base, "now")
	graphProject(t, was)
	_, before, err := graph.LoadFile(was)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(was, dir); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "LEDGER.txt")
	if err := os.WriteFile(src, []byte("id | when | who | what | layer | evidence | catcher | today | gap\n"+
		"B1 | 11-01 | me | changed the session ttl without jobs/purge_sessions.py | purge / DETECT | run 3 | me | no | the nightly purge must change with session lifetime\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out strings.Builder
	if err := cmdGraph([]string{"knowledge", "import", src}, &out); err != nil {
		t.Fatalf("graph knowledge import: %v\n%s", err, out.String())
	}
	s, h, err := graph.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	if h.Repo == before.Repo {
		t.Fatalf("repo %q before and after the move; want a path key that moves with the tree", h.Repo)
	}
	rows, err := knowledge.ReadDir(dir)
	if err != nil || len(rows) != 1 || len(rows[0].AppliesTo) != 1 || rows[0].AppliesTo[0] != "g:"+h.Repo+"#file:jobs/purge_sessions.py" {
		t.Errorf("knowledge rows = %+v, %v; want one row keyed to %s, the repository indexed after the import", rows, err, h.Repo)
	}
	if e := s.Out("les:B1", graph.RevCommit(h.Rev.Commit), graph.AppliesTo); len(e) != 1 || e[0].Dst != "file:jobs/purge_sessions.py" {
		t.Errorf("les:B1 applies_to = %+v; want the purge job's edge in the graph the verb wrote", e)
	}
}

// TestGraphFinding_CarriesSourceAndUnit (W-M1.7, AD19, AC-X.5): the brief's
// finding names where its claim came from and what it is about: the store
// class, the global id of the node its first line is keyed on, and the unit
// that contains that node, all under the index's repository id. The request
// names the purge job's file (W-M1.40: "purge sessions" alone is a claim by
// one name on a unit the request does not name, which the shipped rule
// withholds, so its brief claims no unit).
func TestGraphFinding_CarriesSourceAndUnit(t *testing.T) {
	dir := t.TempDir()
	graphProject(t, dir)
	_, h, err := graph.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	gb, ok := graphBrief("", filepath.Join(dir, "services", "auth"), "s1", "p1", []byte("purge expired sessions in purge_sessions.py"))
	if !ok || gb.Repo != h.Repo || gb.Unit == "" {
		t.Fatalf("graphBrief = repo %q unit %q, %v; want repo %q and a unit", gb.Repo, gb.Unit, ok, h.Repo)
	}
	f, ok := graphFinding(gb, keyGraph, 9, nil)
	if !ok {
		t.Fatal("no finding")
	}
	if err := f.Check(); err != nil {
		t.Errorf("Check: %v", err)
	}
	first := graph.GlobalID(h.Repo, gb.FirstKey())
	if f.Source.Kind != steer.SourceGraph || f.Source.ID != string(first) || f.Source.Tier == "" {
		t.Errorf("source = %+v; want graph, %s, the node's tier", f.Source, first)
	}
	if _, local, ok := graph.SplitGlobal(graph.ID(f.Unit)); !ok || !strings.HasPrefix(string(local), "unit:py:") || f.Unit != string(gb.Unit) {
		t.Errorf("unit = %q; want this repository's unit:py:... containing %s", f.Unit, gb.FirstKey())
	}
}

// TestGraphFinding_ABriefThatClaimsNoUnitPassesCheck (W-M1.38): a brief
// that says its unit is not known opens with the not-known line, which is
// keyed on no node; the hook path names the finding's source by the first
// keyed line, claims no unit for it, and the finding passes Check with the
// message and with its record form.
func TestGraphFinding_ABriefThatClaimsNoUnitPassesCheck(t *testing.T) {
	dir := t.TempDir()
	graphProject(t, dir)
	_, h, err := graph.LoadFile(dir)
	if err != nil {
		t.Fatal(err)
	}
	gb, ok := graphBrief("", dir, "s1", "p1", []byte("Update cleanup.py so the org settings section mentions the timeout."))
	if !ok || len(gb.Lines) < 2 || gb.Lines[0].Role != engine.RoleNotKnown {
		t.Fatalf("graphBrief = %v with %d lines; want a brief that opens with the not-known line\n%s", ok, len(gb.Lines), gb.Explain())
	}
	if gb.Unit != "" || gb.FirstKey() != gb.Lines[1].Key || gb.First != graph.GlobalID(h.Repo, gb.FirstKey()) {
		t.Errorf("unit %q first %q (key %q); want no unit and line 2's node", gb.Unit, gb.First, gb.FirstKey())
	}
	for _, digest := range []func(string) string{nil, func(string) string { return strings.Repeat("0", 64) }} {
		f, ok := graphFinding(gb, keyGraph, 9, digest)
		if !ok {
			t.Fatalf("no finding (record form %v)", digest != nil)
		}
		if err := f.Check(); err != nil {
			t.Errorf("Check (record form %v): %v", digest != nil, err)
		}
		if f.Unit != "" || f.Source.Kind != steer.SourceGraph || f.Source.ID != string(gb.First) {
			t.Errorf("finding unit %q source %+v; want no unit and %s", f.Unit, f.Source, gb.First)
		}
	}
}

// TestHeadCommit_ReadsThroughAWorktree (W-M1.8; a W-M1.4 defect): the index
// header's commit is HEAD, read without git: a branch ref resolved under the
// common dir's refs or its packed-refs (a worktree's HEAD sits in its own
// git dir and the refs in the common dir), or a detached HEAD's own hash;
// C1 outside a repository. Before this, every worktree indexed as C1, so no
// row's rev named a commit and no freshness check could.
func TestHeadCommit_ReadsThroughAWorktree(t *testing.T) {
	a, b, c := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	main := t.TempDir()
	gitdir := filepath.Join(main, ".git")
	write(filepath.Join(gitdir, "HEAD"), "ref: refs/heads/main\n")
	write(filepath.Join(gitdir, "refs", "heads", "main"), a+"\n")
	write(filepath.Join(gitdir, "packed-refs"), "# pack-refs with: peeled fully-peeled sorted\n"+b+" refs/heads/feature\n")
	wt := t.TempDir()
	wtgit := filepath.Join(gitdir, "worktrees", "wt")
	write(filepath.Join(wtgit, "commondir"), "../..\n")
	write(filepath.Join(wtgit, "HEAD"), "ref: refs/heads/feature\n")
	write(filepath.Join(wt, ".git"), "gitdir: "+wtgit+"\n")
	detached := t.TempDir()
	write(filepath.Join(detached, ".git", "HEAD"), c+"\n")
	for name, tc := range map[string]struct{ dir, want string }{
		"main repository, loose ref":             {main, a[:12]},
		"worktree, packed ref in the common dir": {wt, b[:12]},
		"detached HEAD":                          {detached, c[:12]},
		"no repository":                          {t.TempDir(), "C1"},
	} {
		if got, err := headCommit(tc.dir); got != tc.want || err != nil {
			t.Errorf("%s: headCommit = %q, %v; want %q, nil", name, got, err, tc.want)
		}
	}
}

// TestGraphBrief_EvidenceFileHoldsNoWordOfThePrompt (W-M1.9, D160): the
// file the prompt hook writes under the store's graph directory holds the
// selection and the brief, and no word of the prompt: not the prompt line,
// not a token with its weight, not the words a scope row matched.
func TestGraphBrief_EvidenceFileHoldsNoWordOfThePrompt(t *testing.T) {
	dir := t.TempDir()
	graphProject(t, dir)
	storeRoot := t.TempDir()
	// At v5, the scope the file waits on (writeGraphEvidence).
	if err := store.WriteRecordScopeMarker(storeRoot, store.RecordScopeV5); err != nil {
		t.Fatal(err)
	}
	gb, ok := graphBrief(storeRoot, filepath.Join(dir, "services", "auth"), "s1", "p1", []byte("purging the sessions"))
	if !ok {
		t.Fatal("no brief")
	}
	b, err := os.ReadFile(filepath.Join(storeRoot, "graph", "s1-p1.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, word := range []string{"purging", "prompt:", "purg("} {
		if strings.Contains(text, word) {
			t.Errorf("the evidence file holds %q:\n%s", word, text)
		}
	}
	for _, r := range gb.Rows {
		if len(r.Hits) > 0 && strings.Contains(text, "["+strings.Join(r.Hits, " ")+"]") {
			t.Errorf("the evidence file names the words %s matched: %v", r.ID, r.Hits)
		}
	}
	if !strings.Contains(text, "\nbrief:\n"+gb.Text()) || gb.FirstKey() == "" || !strings.Contains(text, string(gb.FirstKey())) {
		t.Errorf("the evidence file lacks the brief or its first node:\n%s", text)
	}
}

// TestUnitOf_WalksContainingDeclaringAndAppliesToEdges (W-M1.7, AD19): a
// finding's unit is reached from the node its first line is keyed on
// through the edges that contain or declare it, or the file a lesson
// applies to, within four nodes; a unit is its own; a node the store
// lacks, or one four hops from its unit, has none.
func TestUnitOf_WalksContainingDeclaringAndAppliesToEdges(t *testing.T) {
	s := graph.NewStore()
	rev := graph.RevCommit("c1")
	node := func(id graph.ID, kind string) {
		s.AssertNode(graph.Node{ID: id, Kind: kind, Tier: graph.Declared, Conf: 1.0, Rev: rev})
	}
	edge := func(src graph.ID, p graph.Pred, dst graph.ID) {
		s.AssertEdge(graph.Edge{Src: src, Pred: p, Dst: dst, Tier: graph.Declared, Conf: 1.0, Rev: rev})
	}
	unit, file := graph.UnitID("py", "jobs"), graph.FileID("jobs/purge.py")
	node(unit, "unit")
	node(file, "file")
	edge(unit, graph.Contains, file)
	syms := []graph.ID{
		graph.SymID("py", "jobs", "type", "jobs.purge.Job"),
		graph.SymID("py", "jobs", "method", "jobs.purge.Job.run"),
		graph.SymID("py", "jobs", "func", "jobs.purge.Job.run.inner"),
	}
	prev := file
	for _, id := range syms {
		node(id, "sym")
		edge(prev, graph.Declares, id)
		prev = id
	}
	lesson := graph.ID("les:INC-1")
	node(lesson, "lesson")
	edge(lesson, graph.AppliesTo, file)
	for name, tc := range map[string]struct{ from, want graph.ID }{
		"the unit itself":               {unit, unit},
		"a file":                        {file, unit},
		"a symbol the file declares":    {syms[0], unit},
		"three hops from the unit":      {syms[1], unit},
		"four hops from the unit":       {syms[2], ""},
		"a lesson applying to the file": {lesson, unit},
		"a node the store lacks":        {graph.FileID("jobs/none.py"), ""},
	} {
		if got := unitOf(s, rev, tc.from); got != tc.want {
			t.Errorf("%s: unitOf(%s) = %q, want %q", name, tc.from, got, tc.want)
		}
	}
}
