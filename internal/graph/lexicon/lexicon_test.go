package lexicon

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

var c1 = graph.RevCommit(graphtest.Commit)

const (
	purge  graph.ID = "sym:py:jobs:func:jobs.purge_sessions.purge"
	insert graph.ID = "sym:py:services/auth:func:auth.db.insert_session"
)

// row is an entry for term made from the nodes of g at ids.
func row(t *testing.T, g *graph.Store, term string, words []string, conf float64, ids ...graph.ID) Entry {
	t.Helper()
	e := Entry{Term: term, ExpandsTo: words, Conf: conf, Prov: Prov{Extractor: "proposer", Version: "m+1"}}
	for _, id := range ids {
		n, ok := g.Node(id, c1)
		if !ok {
			t.Fatalf("no node %s", id)
		}
		it, ok := ItemOf(n)
		if !ok {
			t.Fatalf("no item of %s", id)
		}
		e.Prov.Evidence = append(e.Prov.Evidence, it.Evidence())
	}
	return e
}

func write(t *testing.T, root, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(File))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestLexicon_WhatIsWrittenIsWhatTheEngineReads (AD16): rows written are
// loaded as the engine's terms, the words of a term two rows give in the
// order of how sure each row is, and with them a request in other words
// reaches the code. No file is no lexicon and no error.
func TestLexicon_WhatIsWrittenIsWhatTheEngineReads(t *testing.T) {
	sp := graphtest.New(t)
	root := t.TempDir()
	if terms, stale, err := Load(root, sp.Store, c1); terms != nil || stale != 0 || err != nil {
		t.Errorf("no file: %v, %d, %v; want nothing", terms, stale, err)
	}
	p, err := Write(root, []Entry{
		row(t, sp.Store, "cleanup", []string{"session"}, 0.4, insert),
		row(t, sp.Store, "cleanup", []string{"purge"}, 0.9, purge),
		row(t, sp.Store, "stale login", []string{"sessions"}, 0.5, purge, insert),
	})
	if err != nil || p != filepath.Join(root, filepath.FromSlash(File)) {
		t.Fatalf("Write = %q, %v", p, err)
	}
	terms, stale, err := Load(root, sp.Store, c1)
	if want := map[string][]string{"cleanup": {"purge", "session"}, "stale login": {"sessions"}}; err != nil || stale != 0 || !reflect.DeepEqual(terms, want) {
		t.Fatalf("Load = %v, %d stale, %v; want %v", terms, stale, err, want)
	}
	b := engine.Build(sp.Store, c1, "tidy the nightly cleanup of stale logins", engine.Options{IDF: true, Lexicon: terms})
	if !strings.Contains(b.Text(), "jobs/purge_sessions.py") {
		t.Errorf("the brief names no purge job: %q", b.Text())
	}
	if b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(graph.IgnoreFile))); err != nil || string(b) != graph.IgnoreLines {
		t.Errorf("the ignore file beside it = %q, %v; want graph.IgnoreLines", b, err)
	}
}

// TestLexicon_ARowStandsWhileItsCodeDoes (AD16): a row is dropped, and
// counted, once an item it was made from reads otherwise or is gone, though
// another it names is as it was; a line moved or a body changed is not that.
func TestLexicon_ARowStandsWhileItsCodeDoes(t *testing.T) {
	sp := graphtest.New(t)
	rows := []Entry{row(t, sp.Store, "cleanup", []string{"purge"}, 1, purge, insert), row(t, sp.Store, "login", []string{"session"}, 1, purge)}
	if got, stale := Current(rows, sp.Store, c1); len(got) != 2 || stale != 0 {
		t.Fatalf("unchanged: %d current, %d stale; want both current", len(got), stale)
	}
	change := func(id graph.ID, attrs map[string]string) *graph.Store {
		s := graph.NewStore()
		for _, n := range sp.Store.Nodes(c1) {
			if n.ID == id {
				if attrs == nil {
					continue
				}
				n.Attrs = attrs
			}
			s.AssertNode(n)
		}
		return s
	}
	for _, c := range []struct {
		what  string
		attrs map[string]string
		stale int
	}{
		{"another signature", map[string]string{"sig": "(user)"}, 1},
		{"a doc comment", map[string]string{"sig": "(user, org, expires_at)", "doc": "Writes one row."}, 1},
		{"gone", nil, 1},
		{"another line and value", map[string]string{"sig": "(user, org, expires_at)", "line": "99", "end": "120", "value": "7"}, 0},
	} {
		if got, stale := Current(rows, change(insert, c.attrs), c1); stale != c.stale || len(got) != 2-c.stale {
			t.Errorf("%s: %d current, %d stale; want %d stale", c.what, len(got), stale, c.stale)
		}
	}
}

// TestLexicon_AnItemSaysNoValue (AD16): what is told of a node is its id, a
// signature, a doc comment and a knowledge row's words, never the value of
// a constant; a unit, a table, a session's node and another repository's
// are told of not at all.
func TestLexicon_AnItemSaysNoValue(t *testing.T) {
	attrs := map[string]string{"sig": "(a)", "doc": "D.", "value": "hunter2", "title": "T", "text": "X.", "line": "3"}
	for id, want := range map[graph.ID]Item{
		"sym:py:a:func:a.f": {Sig: "(a)", Doc: "D."}, "sym:py:a:const:a.C": {Sig: "(a)", Doc: "D."}, "file:a/b.py": {},
	} {
		want.ID = id
		kind, _, _ := strings.Cut(string(id), ":")
		if got, ok := ItemOf(graph.Node{ID: id, Kind: kind, Attrs: attrs}); !ok || got != want {
			t.Errorf("%s = %+v, %v; want %+v", id, got, ok, want)
		}
	}
	if got, ok := ItemOf(graph.Node{ID: "dec:7", Kind: "decision", Attrs: attrs}); !ok || got != (Item{ID: "dec:7", Text: "T X."}) {
		t.Errorf("a decision = %+v, %v", got, ok)
	}
	for id, kind := range map[graph.ID]string{"unit:py:a": "unit", "tbl:t": "table", "sym:py:a:mod:a": "mod", "session:s": graph.SessionKinds()[0], graph.GlobalID("h/o/r", "file:a.py"): "file"} {
		if got, ok := ItemOf(graph.Node{ID: id, Kind: kind, Attrs: attrs}); ok {
			t.Errorf("%s is told of: %+v", id, got)
		}
	}
	it := Item{ID: "sym:py:jobs:func:jobs.purge_sessions.purge", Sig: "(older_than)", Doc: "Deletes rows."}
	for word, want := range map[string]bool{"purge": true, "Sessions": true, "older": true, "deleted": true, "cleanup": false, "": false, "the": false, "purge rows": false} {
		if it.Holds(word) != want {
			t.Errorf("Holds(%q) = %v", word, !want)
		}
	}
}

// TestLexicon_AFileThatDoesNotReadIsTheError (AD16): a file under another
// schema, over a bound, or with a row that is not a term and its words is
// an error naming the file, and gives no term: a clone controls it, and what
// is in it is printed.
func TestLexicon_AFileThatDoesNotReadIsTheError(t *testing.T) {
	g := graphtest.New(t).Store
	good := `{"term":"cleanup","expands_to":["purge"],"conf":0.5,"prov":{"extractor":"proposer","version":"m+1","evidence":["x sym:a"]}}`
	file := func(rows string) string { return `{"schema":1,"entries":[` + rows + `]}` }
	part := func(old, new string) string {
		if strings.Count(good, old) != 1 {
			t.Fatalf("%q is in the row %d times", old, strings.Count(good, old))
		}
		return file(good + "," + strings.Replace(good, old, new, 1))
	}
	root := t.TempDir()
	if write(t, root, file(good)); true {
		if es, err := Read(root); err != nil || len(es) != 1 {
			t.Fatalf("premise: the good file reads as %v, %v", es, err)
		}
	}
	for what, c := range map[string]struct{ body, want string }{
		"no json":               {"{", File},
		"another schema":        {`{"schema":2,"entries":[]}`, "schema 2"},
		"a term of no word":     {part(`"cleanup"`, `"the"`), "row 2"},
		"a control character":   {part(`"cleanup"`, `"clean\u001b[31mup"`), "row 2"},
		"a long term":           {part(`"cleanup"`, `"`+strings.Repeat("a", MaxTermBytes+1)+`"`), "row 2"},
		"no words":              {part(`["purge"]`, `[]`), "row 2"},
		"a fourth word":         {part(`["purge"]`, `["a1","b1","c1","d1"]`), "row 2"},
		"two words as one":      {part(`["purge"]`, `["purge rows"]`), "row 2"},
		"a word none reads":     {part(`["purge"]`, `["the"]`), "row 2"},
		"a word in capitals":    {part(`["purge"]`, `["Purge"]`), "row 2"},
		"no evidence":           {part(`["x sym:a"]`, `[]`), "row 2"},
		"sure of nothing":       {part(`0.5`, `0`), "row 2"},
		"more than sure":        {part(`0.5`, `1.5`), "row 2"},
		"one row over the most": {file(strings.Repeat(good+",", MaxEntries) + good), fmt.Sprint(MaxEntries)},
		"over the cap":          {file(good) + strings.Repeat(" ", MaxFileBytes), "cap"},
	} {
		write(t, root, c.body)
		terms, _, err := Load(root, g, c1)
		if err == nil || terms != nil || !strings.Contains(err.Error(), "lexicon.json") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, %v; want an error naming the file and %q", what, terms, err, c.want)
		}
		if err != nil && strings.ContainsRune(err.Error(), 0x1b) {
			t.Errorf("%s: the error holds the file's escape: %q", what, err)
		}
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(File)), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Load(dir, g, c1); !errors.Is(err, regfile.ErrNotRegular) {
		t.Errorf("a directory by the file's name: %v; want ErrNotRegular", err)
	}
}

// TestLexicon_WriteHoldsToWhatReadTakes (AD16): a row Read would refuse, or
// one more than the most, is not written, and the file there before stands.
func TestLexicon_WriteHoldsToWhatReadTakes(t *testing.T) {
	g := graphtest.New(t).Store
	good := row(t, g, "cleanup", []string{"purge"}, 1, purge)
	bad := good
	bad.ExpandsTo = []string{"purge rows"}
	many := make([]Entry, MaxEntries+1)
	for i := range many {
		many[i] = good
	}
	root := t.TempDir()
	for what, es := range map[string][]Entry{"a bad row": {good, bad}, "one too many": many} {
		if _, err := Write(root, es); err == nil {
			t.Errorf("%s was written", what)
		}
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(File))); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the file is there: %v", what, err)
		}
	}
	if _, err := Write(root, many[:MaxEntries]); err != nil {
		t.Errorf("the most rows a file holds: %v", err)
	}
	if es, err := Read(root); err != nil || len(es) != MaxEntries {
		t.Errorf("read back %d rows, %v; want %d", len(es), err, MaxEntries)
	}
}
