package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/baseline"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/knowledge"
	"github.com/altrace-dev-role/rashomon/internal/hook"
	"github.com/altrace-dev-role/rashomon/internal/selfguard"
	"github.com/altrace-dev-role/rashomon/internal/store"
)

const (
	knowLedger = "id | when | who | what | layer | evidence | catcher | today | gap\n" +
		"B1 | 11-01 | me | changed the session ttl without jobs/purge_sessions.py | purge / DETECT | run 3 | me | no | the nightly purge must change with session lifetime\n"
	knowClause = "the nightly purge must change with session lifetime"
	// incTitle is the title of les:INC-212, the lesson the specimen's
	// graph.json declares (graphProject): a row with no file under
	// .rashomon/knowledge, so its binding holds the index's node alone.
	incTitle = "INC-212 session purge raced the TTL"
	// knowBoth is the trust command for the specimen's two rows, by id.
	knowBoth = "rashomon graph knowledge trust les:B1 les:INC-212"
)

// knowRepoAt indexes the specimen repository in dir and imports knowLedger
// into it from dir, so les:B1 (from .rashomon/knowledge) and les:INC-212
// (from graph.json) are in the index and held; it returns the import's
// output. The store is RASHOMON_HOME's, set by the caller.
func knowRepoAt(t *testing.T, dir string) string {
	t.Helper()
	graphProject(t, dir)
	src := filepath.Join(t.TempDir(), "LEDGER.txt")
	if err := os.WriteFile(src, []byte(knowLedger), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	var out strings.Builder
	if err := cmdGraph([]string{"knowledge", "import", src}, &out); err != nil {
		t.Fatalf("graph knowledge import: %v\n%s", err, out.String())
	}
	return out.String()
}

// newKnowRepo is knowRepoAt under a fresh store at RASHOMON_HOME, with no
// agent signal: the store's root and the repository.
func newKnowRepo(t *testing.T) (storeRoot, dir string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("RASHOMON_HOME", home)
	t.Setenv(selfguard.EnvClaudeCode, "")
	st, err := store.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	out := knowRepoAt(t, dir)
	if !strings.Contains(out, "2 row(s) held: the agent is not sent them until you trust them. To read and trust them, in a terminal:\n"+knowBoth+"\n") {
		t.Fatalf("the import's tail = %q, want both rows held with their trust command", out)
	}
	return st.Root(), dir
}

// knowTTY is the terminal the verb asks on: what it was shown, and the
// answer typed, or the shown digest's first 8 characters when answer is "".
type knowTTY struct {
	shown  bytes.Buffer
	answer string
	read   bool
}

var knowShownDigest = regexp.MustCompile(`digest ([0-9a-f]{64})\n`)

func (p *knowTTY) Write(b []byte) (int, error) { return p.shown.Write(b) }

func (p *knowTTY) Read(b []byte) (int, error) {
	if p.read {
		return 0, io.EOF
	}
	p.read = true
	answer := p.answer
	if m := knowShownDigest.FindStringSubmatch(p.shown.String()); answer == "" && m != nil {
		answer = m[1][:8]
	}
	return copy(b, answer+"\n"), nil
}

// atKnowTerminal makes p the terminal the verb asks on, or no terminal when
// err is set.
func atKnowTerminal(t *testing.T, p *knowTTY, err error) {
	t.Helper()
	old := knowTerminal
	knowTerminal = func() (io.Reader, io.Writer, func(), error) {
		if err != nil {
			return nil, nil, nil, err
		}
		return p, p, func() {}, nil
	}
	t.Cleanup(func() { knowTerminal = old })
}

func knowRun(args ...string) (string, error) {
	var out strings.Builder
	err := cmdGraph(append([]string{"knowledge"}, args...), &out)
	return out.String(), err
}

func knowBound(t *testing.T, storeRoot string) []hook.KnowBinding {
	t.Helper()
	b, err := hook.ReadKnowBindings(storeRoot)
	if err != nil {
		t.Fatal(err)
	}
	return b.Bindings
}

// knowFile is the one file the import wrote under .rashomon/knowledge.
func knowFile(t *testing.T, dir string) string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, knowledge.Dir, "*.json"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("knowledge files = %v, %v, want one", paths, err)
	}
	return paths[0]
}

// knowEdit replaces old with new in the import's file, as a pull would.
func knowEdit(t *testing.T, dir, old, new string) {
	t.Helper()
	path := knowFile(t, dir)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(old)) {
		t.Fatalf("%s holds no %q", path, old)
	}
	if err := os.WriteFile(path, bytes.ReplaceAll(data, []byte(old), []byte(new)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestKnowTrust_BindsOnTheTypedDigestOnly (rulings 48, 49, 62): the bare verb
// lists both rows held and binds nothing; with an id, the row is shown whole
// on the terminal, never stdout, and bound only when the digest's first 8
// characters are typed back there. A wrong answer and no terminal bind
// nothing. Binding one row leaves the other held; a graph file's row binds
// from the index alone; untrust removes only the binding it names.
func TestKnowTrust_BindsOnTheTypedDigestOnly(t *testing.T) {
	storeRoot, _ := newKnowRepo(t)

	out, err := knowRun("trust")
	if err != nil || !strings.Contains(out, `held  "les:B1"  "lesson"  `) || !strings.Contains(out, `held  "les:INC-212"  "lesson"  "`+incTitle+`"  `) ||
		!strings.Contains(out, "2 row(s) held: the agent is not sent them until you trust them.") {
		t.Fatalf("bare verb = %q, %v", out, err)
	}
	if len(knowBound(t, storeRoot)) != 0 {
		t.Fatal("the bare verb bound a row")
	}

	atKnowTerminal(t, nil, errors.New("no tty"))
	if _, err := knowRun("trust", "les:B1"); err == nil || !strings.Contains(err.Error(), "there is no terminal to ask on, so nothing was trusted") {
		t.Errorf("no terminal: %v", err)
	}
	wrong := &knowTTY{answer: "00000000"}
	atKnowTerminal(t, wrong, nil)
	if _, err := knowRun("trust", "les:B1"); err == nil || !strings.Contains(err.Error(), "did not match the digest, so nothing was trusted") {
		t.Errorf("wrong answer: %v", err)
	}
	if len(knowBound(t, storeRoot)) != 0 {
		t.Fatal("a wrong answer bound a row")
	}
	if !strings.Contains(wrong.shown.String(), knowClause) {
		t.Errorf("the terminal was not shown the clause:\n%s", wrong.shown.String())
	}

	tty := &knowTTY{}
	atKnowTerminal(t, tty, nil)
	out, err = knowRun("trust", "les:B1")
	if err != nil {
		t.Fatalf("trust: %v\n%s", err, out)
	}
	shown := knowShownDigest.FindStringSubmatch(tty.shown.String())
	if shown == nil || !strings.Contains(out, "trusted 1 row(s) at digest "+shown[1][:8]+", ") || !strings.Contains(out, "\n  undo: rashomon graph knowledge untrust les:B1\n") {
		t.Errorf("trust output = %q, want the digest the terminal showed", out)
	}
	if strings.Contains(out, knowClause) {
		t.Errorf("stdout carries the row's words: %q", out)
	}
	b := knowBound(t, storeRoot)
	if len(b) != 1 || b[0].ID != "les:B1" || b[0].Decl == "" || len(b[0].Lists) != 1 {
		t.Fatalf("bindings = %+v, want les:B1 alone, with its declaration and its list", b)
	}
	if out, err := knowRun("trust"); err != nil || strings.Contains(out, `held  "les:B1"`) || !strings.Contains(out, `held  "les:INC-212"`) || !strings.Contains(out, "1 row(s) held: ") {
		t.Errorf("bare verb after les:B1 is trusted = %q, %v", out, err)
	}

	atKnowTerminal(t, &knowTTY{}, nil)
	if out, err := knowRun("trust", "les:INC-212"); err != nil {
		t.Fatalf("trust les:INC-212: %v\n%s", err, out)
	}
	b = knowBound(t, storeRoot)
	if len(b) != 2 || b[1].ID != "les:INC-212" || b[1].Decl != "" || len(b[1].Lists) != 0 || len(b[1].Places) != 2 {
		t.Fatalf("bindings = %+v, want les:INC-212 bound from the index alone, at its two places", b)
	}
	if out, err := knowRun("trust"); err != nil || !strings.Contains(out, "no row of this repository is held") {
		t.Errorf("bare verb after both are trusted = %q, %v", out, err)
	}

	out, err = knowRun("untrust", "les:B1", "les:B9")
	if err != nil || !strings.Contains(out, "les:B9: not trusted\n") ||
		!strings.Contains(out, "untrusted les:B1: from the next prompt on it is not sent to the agent; a brief already written for the last prompt may still be read until then\n") {
		t.Errorf("untrust = %q, %v", out, err)
	}
	if b := knowBound(t, storeRoot); len(b) != 1 || b[0].ID != "les:INC-212" {
		t.Errorf("bindings after untrust les:B1 = %+v, want les:INC-212 alone", b)
	}
}

// TestKnowTrust_RefusesWhatItCannotShowTrue: an agent signal refuses a bind
// and an untrust, not the bare list; ids with --all, an unknown id, an id
// under .rashomon/knowledge the index does not hold, and an id whose index
// differs from its files (by id or under --all) bind nothing.
func TestKnowTrust_RefusesWhatItCannotShowTrue(t *testing.T) {
	storeRoot, dir := newKnowRepo(t)
	atKnowTerminal(t, &knowTTY{}, nil)

	t.Setenv(selfguard.EnvClaudeCode, "1")
	if _, err := knowRun("trust", "les:B1"); err == nil || !strings.Contains(err.Error(), "a trusted row is sent to your agent") {
		t.Errorf("trust under an agent signal: %v", err)
	}
	if _, err := knowRun("untrust", "les:B1"); err == nil || !strings.Contains(err.Error(), "untrusting a row stops it reaching your agent") {
		t.Errorf("untrust under an agent signal: %v", err)
	}
	if out, err := knowRun("trust"); err != nil || !strings.Contains(out, `held  "les:B1"`) {
		t.Errorf("the bare list under an agent signal = %q, %v", out, err)
	}
	t.Setenv(selfguard.EnvClaudeCode, "")

	if _, err := knowRun("trust", "--all", "les:B1"); err == nil || !strings.Contains(err.Error(), "takes ids or --all, not both") {
		t.Errorf("--all with an id: %v", err)
	}
	if _, err := knowRun("trust", "les:NOPE"); err == nil || !strings.Contains(err.Error(), `"les:NOPE" is not a knowledge row of this repository`) {
		t.Errorf("unknown id: %v", err)
	}

	// A second file under .rashomon/knowledge, not indexed yet.
	data, err := os.ReadFile(knowFile(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, knowledge.Dir, "zz-copy.json"), bytes.ReplaceAll(data, []byte("B1"), []byte("B2")), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := knowRun("trust", "les:B2"); err == nil || !strings.Contains(err.Error(), `"les:B2" is under .rashomon/knowledge but not in the index`) {
		t.Errorf("an id not in the index: %v", err)
	}
	if out, _ := knowRun("trust"); !strings.Contains(out, "1 row(s) under .rashomon/knowledge are not in the index yet") {
		t.Errorf("the bare list does not count the row the index lacks: %q", out)
	}
	if err := os.Remove(filepath.Join(dir, knowledge.Dir, "zz-copy.json")); err != nil {
		t.Fatal(err)
	}

	knowEdit(t, dir, knowClause, "the purge can wait")
	for _, args := range [][]string{{"trust", "les:B1"}, {"trust", "--all"}} {
		if _, err := knowRun(args...); err == nil || !strings.Contains(err.Error(), `the index differs from the files under .rashomon/knowledge for "les:B1"`) {
			t.Errorf("%v with the index behind its files: %v", args, err)
		}
	}
	if len(knowBound(t, storeRoot)) != 0 {
		t.Error("a refused trust bound a row")
	}
}

// TestKnowTrust_ImportRebindsOnlyItsOwnMove (the director's 7:57 PM input):
// a trusted row whose words stand and whose list of files this import moved
// is bound again with a line naming the files; one whose list moved by
// anything else stays held in the third form, and an agent's import binds
// nothing.
func TestKnowTrust_ImportRebindsOnlyItsOwnMove(t *testing.T) {
	storeRoot, dir := newKnowRepo(t)
	atKnowTerminal(t, &knowTTY{}, nil)
	if _, err := knowRun("trust", "les:B1"); err != nil {
		t.Fatal(err)
	}
	read := func() []hook.KnowItem {
		s, h, err := graph.LoadFile(dir)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := knowledge.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		return hook.KnowState(s, graph.RevCommit(h.Rev.Commit), rows)
	}
	before := read()

	// A pull moves the list and the index is built again: same words.
	knowEdit(t, dir, "#file:jobs/purge_sessions.py", "#file:jobs/other.py")
	var idx strings.Builder
	if err := cmdGraph([]string{"index"}, &idx); err != nil {
		t.Fatalf("graph index: %v\n%s", err, idx.String())
	}
	after := read()

	// No move across the import: the third form holds it.
	var out strings.Builder
	if err := knowImportTail(dir, after, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "2 row(s) held: ") || !strings.Contains(out.String(), "\n"+knowBoth+"\n") || strings.Contains(out.String(), "still trusted") {
		t.Errorf("a list the import did not move: %q", out.String())
	}
	t.Setenv(selfguard.EnvClaudeCode, "1")
	out.Reset()
	if err := knowImportTail(dir, before, &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "still trusted") {
		t.Errorf("an agent's import bound a row: %q", out.String())
	}
	t.Setenv(selfguard.EnvClaudeCode, "")
	out.Reset()
	if err := knowImportTail(dir, before, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `still trusted "les:B1": its words are the ones you trusted; files added "jobs/other.py"; files dropped "jobs/purge_sessions.py"`+"\n") ||
		!strings.HasSuffix(out.String(), "1 row(s) held: the agent is not sent them until you trust them. To read and trust them, in a terminal:\nrashomon graph knowledge trust les:INC-212\n") {
		t.Errorf("the import's own move = %q", out.String())
	}
	b := knowBound(t, storeRoot)
	if len(b) != 1 || len(b[0].Places) != 1 || b[0].Places[0] != "file:jobs/other.py" {
		t.Errorf("bindings after the rebind = %+v, want les:B1 at its new place", b)
	}
}

// knowHeldBoth is the first form for the specimen's two rows, in either
// order: both target jobs/purge_sessions.py, so brief order may tie them.
var knowHeldBoth = regexp.MustCompile(`rashomon: 2 rows in this repository's \.rashomon folder are not trusted yet,\n` +
	`so the agent was not sent them\. To read and trust them, in a terminal:\n` +
	`rashomon graph knowledge trust (les:B1 les:INC-212|les:INC-212 les:B1)(\n|$)`)

// TestKnowTrust_PromptAndBriefHoldUntilTrusted (rulings 48, 60 and 61): the
// prompt says once per session that both rows are not trusted yet, with the
// trust command, and neither the brief nor the typed graph brief carries
// either row; once trusted, the typed brief and the next prompt's brief
// carry the graph file's lesson (the positive control: the hold, not an
// empty brief, kept it out before).
func TestKnowTrust_PromptAndBriefHoldUntilTrusted(t *testing.T) {
	e := newLessonEnv(t)
	t.Setenv(selfguard.EnvClaudeCode, "")
	if out := knowRepoAt(t, e.cwd); !strings.Contains(out, knowBoth) {
		t.Fatalf("import = %q", out)
	}
	const prompt = "change the session ttl in jobs/purge_sessions.py"
	e.start("s1")
	first := e.prompt("s1", "p1", prompt)
	if !knowHeldBoth.MatchString(first.system + "\n" + first.context) {
		t.Errorf("first prompt carries no held line for both rows:\nsystem: %s\ncontext: %s", first.system, first.context)
	}
	if strings.Contains(first.context, knowClause) || strings.Contains(first.context, incTitle) {
		t.Errorf("the brief carries a held row:\n%s", first.context)
	}
	if again := e.prompt("s1", "p2", prompt); strings.Contains(again.system+again.context, "is not trusted yet") {
		t.Errorf("the held line printed twice in one session:\n%s%s", again.system, again.context)
	}
	var typed strings.Builder
	if err := cmdGraph([]string{"brief", "--prompt", prompt}, &typed); err != nil ||
		!strings.Contains(typed.String(), "held: 2 row(s) of .rashomon not trusted, so not in this brief") || strings.Contains(typed.String(), incTitle) {
		t.Errorf("typed brief = %q, %v", typed.String(), err)
	}

	atKnowTerminal(t, &knowTTY{}, nil)
	if out, err := knowRun("trust", "--all"); err != nil || !strings.Contains(out, "trusted 2 row(s) at digest ") {
		t.Fatalf("trust --all = %q, %v", out, err)
	}
	typed.Reset()
	if err := cmdGraph([]string{"brief", "--prompt", prompt}, &typed); err != nil || strings.Contains(typed.String(), "held: ") || !strings.Contains(typed.String(), incTitle) {
		t.Errorf("typed brief after the trust = %q, %v", typed.String(), err)
	}
	later := e.prompt("s1", "p3", prompt)
	if strings.Contains(later.system+later.context, "is not trusted yet") {
		t.Errorf("a trusted row is still named held:\n%s%s", later.system, later.context)
	}
	if !strings.Contains(later.context, incTitle) {
		t.Errorf("the next prompt's brief does not carry the trusted lesson (the verb says it is sent from the next prompt on):\n%s", later.context)
	}
}

// TestKnowTrust_PromptLineForms (rulings 60 and 117): the first form in its
// ruled line breaks, the third wrapped at 80 columns, and the command names
// at most 8 ids, each safe to paste; with none safe it is the bare verb.
func TestKnowTrust_PromptLineForms(t *testing.T) {
	if got := knowPromptLine(knowFormHeld, []string{"les:B1", "les:B2"}, "rashomon"); got != "rashomon: 2 rows in this repository's .rashomon folder are not trusted yet,\n"+
		"so the agent was not sent them. To read and trust them, in a terminal:\nrashomon graph knowledge trust les:B1 les:B2" {
		t.Errorf("first form, two ids:\n%s", got)
	}
	third := knowPromptLine(knowFormChanged, []string{"les:B1"}, "rashomon")
	for _, line := range strings.Split(third, "\n") {
		if len(line) > 80 {
			t.Errorf("third form line over 80 columns: %q", line)
		}
	}
	if !strings.HasSuffix(third, "\nrashomon graph knowledge trust les:B1") || !strings.Contains(strings.ReplaceAll(third, "\n", " "), "has the same words but not the same list of files it applies to") {
		t.Errorf("third form:\n%s", third)
	}
	var ids []string
	for _, id := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9"} {
		ids = append(ids, "les:"+id)
	}
	if got := knowTrustCommand("rashomon", append([]string{"les:$(rm -rf ~)"}, ids...)); got != "rashomon graph knowledge trust les:a1 les:a2 les:a3 les:a4 les:a5 les:a6 les:a7 les:a8" {
		t.Errorf("command = %q, want the first 8 safe ids", got)
	}
	if got := knowTrustCommand("rashomon", []string{"les:a b", strings.Repeat("x", 65)}); got != "rashomon graph knowledge trust" {
		t.Errorf("command with no safe id = %q, want the bare verb", got)
	}
}

// indexRows adds rows to the index at root as graph index adds the files
// under .rashomon/knowledge (index.go: knowledge.Records under the index's
// repository at its revision), keeping its header: for a fixture that writes
// its index by hand before its knowledge rows, so the rows are in the index a
// person's trust binds against. A row on disk that the index does not hold is
// never trusted.
func indexRows(t testing.TB, root string, rows []knowledge.Row) {
	t.Helper()
	s, h, err := graph.LoadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range knowledge.Records(rows, h.Repo, graph.RevCommit(h.Rev.Commit)) {
		switch {
		case rec.Node != nil:
			s.AssertNode(*rec.Node)
		case rec.Edge != nil:
			s.AssertEdge(*rec.Edge)
		}
	}
	if err := graph.SaveFile(root, s, h); err != nil {
		t.Fatal(err)
	}
}

// indexedBindings is what the trust verb binds for every knowledge row the
// index at or above dir holds, read as the verb reads them (hook.KnowState
// over the index at its revision and the rows under .rashomon/knowledge),
// for a test whose subject is a reader of trusted rows. It fails where the
// index holds none, or where a row's index node differs from its files,
// since the verb binds nothing for such a row.
func indexedBindings(t testing.TB, dir string) *hook.KnowBindings {
	t.Helper()
	root := graph.FindIndex(dir)
	if root == "" {
		t.Fatalf("indexedBindings: no index at or above %s", dir)
	}
	s, h, err := graph.LoadFile(root)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := knowledge.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	b := &hook.KnowBindings{}
	for _, it := range hook.KnowState(s, graph.RevCommit(h.Rev.Commit), rows) {
		if !it.InIndex {
			continue
		}
		if !it.IndexAgrees() {
			t.Fatalf("indexedBindings: the index at %s differs from its files for %s", root, it.ID)
		}
		b.Bind(it.Binding(baseline.Key(root), 1))
	}
	if len(b.Bindings) == 0 {
		t.Fatalf("indexedBindings: the index at %s holds no knowledge row", root)
	}
	return b
}

// trustIndexed is the person's trust of every row indexedBindings gives for
// dir, added to the bindings file under storeRoot, where the readers under
// test read it. It refuses a storeRoot outside the system's temporary
// directory, so it never writes a person's own store.
func trustIndexed(t testing.TB, storeRoot, dir string) {
	t.Helper()
	tmp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at, err := filepath.EvalSymlinks(storeRoot)
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(tmp, at); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("trustIndexed: %s is not under %s; it writes only a test's own store", storeRoot, tmp)
	}
	b, err := hook.ReadKnowBindings(storeRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range indexedBindings(t, dir).Bindings {
		b.Bind(x)
	}
	if err := hook.WriteKnowBindings(storeRoot, b); err != nil {
		t.Fatal(err)
	}
}
