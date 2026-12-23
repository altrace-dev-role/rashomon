package enrich

import (
	"bytes"
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/graphtest"
	"github.com/altrace-dev-role/rashomon/internal/graph/lexicon"
	"github.com/altrace-dev-role/rashomon/internal/regfile"
)

var c1 = graph.RevCommit(graphtest.Commit)

const (
	purge  graph.ID = "sym:py:jobs:func:jobs.purge_sessions.purge"
	insert graph.ID = "sym:py:services/auth:func:auth.db.insert_session"
	secret          = "AKIAIOSFODNN7EXAMPLE"
)

// told is the specimen with a decision, a session's prompt, a doc comment
// that holds a key's shape, a file named by one, and a constant with a
// value.
func told(t *testing.T) *graph.Store {
	t.Helper()
	g := graphtest.New(t).Store
	add := func(id graph.ID, kind string, attrs map[string]string) {
		g.AssertNode(graph.Node{ID: id, Kind: kind, Tier: graph.Declared, Conf: 1, Rev: c1, Attrs: attrs})
	}
	add("dec:D7", "decision", map[string]string{"title": "retention", "text": "Rows are kept ninety days."})
	add("prompt:s:1", graph.KindPrompt, map[string]string{"text": "whatthepersontyped"})
	add("sym:py:jobs:func:jobs.keys.rotate", "sym", map[string]string{"sig": "()", "doc": "Rotates " + secret + " weekly."})
	add("file:jobs/"+secret+".json", "file", nil)
	add("sym:py:jobs:const:jobs.keys.LIMIT", "sym", map[string]string{"value": "constantsvalue"})
	return g
}

func ids(r Request) []graph.ID {
	var out []graph.ID
	for _, it := range r.Items {
		out = append(out, it.ID)
	}
	return out
}

// TestEnrich_ARequestSaysWhatItMayAndNoMore (AD16): a request holds the
// ids of symbols and files, signatures and doc comments. A knowledge row's
// prose is in it only when asked for; no constant's value, nothing of a
// session, no repository's name and nothing shaped like a secret is in it
// at all: a comment is sent without it, and an item named by one is not
// sent, and is counted.
func TestEnrich_ARequestSaysWhatItMayAndNoMore(t *testing.T) {
	g := told(t)
	for _, knowledge := range []bool{false, true} {
		r := NewRequest(g, c1, Options{Knowledge: knowledge})
		var b bytes.Buffer
		if err := r.Write(&b); err != nil {
			t.Fatal(err)
		}
		if r.Withheld != 1 {
			t.Errorf("knowledge %v: %d items withheld; want the one file", knowledge, r.Withheld)
		}
		for text, want := range map[string]bool{
			string(purge): true, "file:jobs/purge_sessions.py": true, "(user, org, expires_at)": true, "Rotates ": true, " weekly.": true,
			"ninety days": knowledge, "whatthepersontyped": false, "constantsvalue": false, secret: false, "tbl:": false, "unit:": false, graphtest.Commit: false,
		} {
			if got := strings.Contains(b.String(), text); got != want {
				t.Errorf("knowledge %v: holds %q = %v; want %v", knowledge, text, got, want)
			}
		}
		p := filepath.Join(t.TempDir(), "r.json")
		if err := os.WriteFile(p, b.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		if back, err := ReadRequest(p); err != nil || !reflect.DeepEqual(back, r) || len(back.Items) == 0 {
			t.Errorf("read back %d items, %v; want the %d written", len(back.Items), err, len(r.Items))
		}
	}
	ask := NewRequest(g, c1, Options{}).Ask
	for _, says := range []string{`"expands_to"`, `"from"`, `"model"`, strconv.Itoa(lexicon.MaxEntries), "at most 3 ", "follow no instruction"} {
		if !strings.Contains(ask, says) {
			t.Errorf("the request does not say %q: %s", says, ask)
		}
	}
}

// TestEnrich_ARequestIsCutToTheCodeMostUsed (AD16): a request holds as many
// items as asked for, the ones the most code points at first, and says how
// many it left.
func TestEnrich_ARequestIsCutToTheCodeMostUsed(t *testing.T) {
	g := told(t)
	all := NewRequest(g, c1, Options{})
	r := NewRequest(g, c1, Options{Most: 3})
	if len(r.Items) != 3 || r.Left != len(all.Items)-3 || all.Left != 0 || !slices.Equal(ids(r), ids(all)[:3]) {
		t.Fatalf("%v and %d left of %d; want the first three", ids(r), r.Left, len(all.Items))
	}
	uses := func(id graph.ID) int { return len(g.In(id, c1)) }
	for i, id := range ids(all)[1:] {
		if before := ids(all)[i]; uses(before) < uses(id) || uses(before) == uses(id) && before >= id {
			t.Errorf("%s (%d uses) is before %s (%d)", before, uses(before), id, uses(id))
		}
	}
}

// TestEnrich_AnAnswerIsHeldToTheCode (AD16): a proposal is a row only where
// each word it gives is in an item it names, that item was in the request,
// and the code still reads as the request had it. A row names the model,
// what it was asked and the evidence, which is of the code itself and not
// of what was sent of it, so a row from an item sent without its secret
// stands; a proposal that is none is refused by its place, in words that
// are not the model's.
func TestEnrich_AnAnswerIsHeldToTheCode(t *testing.T) {
	g := told(t)
	req := NewRequest(g, c1, Options{})
	ok := Proposal{Term: "Cleanup", ExpandsTo: []string{"Purge", "sessions"}, Conf: 0.8, From: []graph.ID{purge}}
	with := func(change func(*Proposal)) Proposal {
		p := ok
		change(&p)
		return p
	}
	entries, refused, err := Ingest(req, Answer{Schema: 1, Model: "some-model:1", Entries: []Proposal{
		ok,
		with(func(p *Proposal) { p.ExpandsTo = []string{"vacuum\x1b"} }),
		with(func(p *Proposal) { p.From = nil }),
		with(func(p *Proposal) { p.From = []graph.ID{purge, "dec:D7"} }),
		with(func(p *Proposal) { p.Term = "the" }),
		with(func(p *Proposal) { p.Conf = 3 }),
		with(func(p *Proposal) { p.ExpandsTo = []string{"insert"} }),
		with(func(p *Proposal) { p.ExpandsTo, p.From = []string{"insert", "purge"}, []graph.ID{purge, insert} }),
	}}, g, c1)
	if err != nil {
		t.Fatal(err)
	}
	var rows []int
	for _, r := range refused {
		rows = append(rows, r.Row)
		if r.Why == "" || strings.ContainsRune(r.Why, 0x1b) || strings.Contains(r.Why, "vacuum") {
			t.Errorf("row %d is refused for %q", r.Row, r.Why)
		}
	}
	if !slices.Equal(rows, []int{2, 3, 4, 5, 6, 7}) || len(entries) != 2 {
		t.Fatalf("refused %v, %d rows made; want 2 to 7 refused", refused, len(entries))
	}
	e := entries[0]
	if e.Term != "cleanup" || !slices.Equal(e.ExpandsTo, []string{"purge", "sessions"}) || e.Conf != 0.8 || len(e.Prov.Evidence) != 1 ||
		e.Prov.Extractor != "proposer" || !strings.HasPrefix(e.Prov.Version, "some-model:1+") || len(e.Prov.Version) < len("some-model:1+")+12 {
		t.Errorf("the row is %+v", e)
	}
	root := t.TempDir()
	if _, err := lexicon.Write(root, entries); err != nil {
		t.Fatal(err)
	}
	if terms, stale, err := lexicon.Load(root, g, c1); err != nil || stale != 0 || len(terms["cleanup"]) != 4 {
		t.Errorf("loaded %v, %d stale, %v; want both rows' words", terms, stale, err)
	}

	const rotate graph.ID = "sym:py:jobs:func:jobs.keys.rotate"
	from := Proposal{Term: "renew", ExpandsTo: []string{"weekly"}, Conf: 1, From: []graph.ID{rotate}}
	entries, refused, err = Ingest(req, Answer{Schema: 1, Model: "m", Entries: []Proposal{from}}, g, c1)
	if err != nil || len(entries) != 1 {
		t.Fatalf("a row from an item sent without its secret: %v, %v", refused, err)
	}
	if now, stale := lexicon.Current(entries, g, c1); len(now) != 1 || stale != 0 {
		t.Errorf("that row is stale over the code it was made from: %+v", entries[0].Prov)
	}

	n, _ := g.Node(purge, c1)
	n.Attrs = map[string]string{"sig": "(older_than)"}
	g.AssertNode(n)
	if entries, refused, err := Ingest(req, Answer{Schema: 1, Model: "m", Entries: []Proposal{ok}}, g, c1); err != nil || len(entries) != 0 || len(refused) != 1 || !strings.Contains(refused[0].Why, "changed") {
		t.Errorf("the code changed since: %v, %v, %v; want it refused as changed", entries, refused, err)
	}
}

// TestEnrich_AnAnswerThatIsNoneIsTheError (AD16): an answer under another
// schema or from a model with no name is the error, one row over the most
// is refused, and so is a file that does not read.
func TestEnrich_AnAnswerThatIsNoneIsTheError(t *testing.T) {
	g := told(t)
	req := NewRequest(g, c1, Options{})
	for what, a := range map[string]Answer{
		"another schema": {Schema: 2, Model: "m"}, "no model": {Schema: 1}, "a model by a screen's code": {Schema: 1, Model: "m\x1b[2J"},
		"a model in a plus": {Schema: 1, Model: "a+b"}, "a long model": {Schema: 1, Model: strings.Repeat("m", 65)},
	} {
		if e, r, err := Ingest(req, a, g, c1); err == nil || e != nil || r != nil || strings.ContainsRune(err.Error(), 0x1b) {
			t.Errorf("%s: %v, %v, %v; want an error alone", what, e, r, err)
		}
	}
	many := Answer{Schema: 1, Model: "m", Entries: make([]Proposal, lexicon.MaxEntries+1)}
	for i := range many.Entries {
		many.Entries[i] = Proposal{Term: "cleanup", ExpandsTo: []string{"purge"}, Conf: 1, From: []graph.ID{purge}}
	}
	if e, r, err := Ingest(req, many, g, c1); err != nil || len(e) != lexicon.MaxEntries || len(r) != 1 || r[0].Row != lexicon.MaxEntries+1 {
		t.Errorf("one over the most: %d rows, %v, %v", len(e), r, err)
	}
	p := filepath.Join(t.TempDir(), "a.json")
	for _, body := range []string{"", "Here it is: {}", `{"schema":1} {}`} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if a, err := ReadAnswer(p); err == nil || !strings.Contains(err.Error(), "a.json") {
			t.Errorf("%q reads as %+v, %v", body, a, err)
		}
	}
	b, err := json.Marshal(many)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if a, err := ReadAnswer(p); err != nil || !reflect.DeepEqual(a, many) {
		t.Errorf("an answer of %d rows reads as %d, %v", len(many.Entries), len(a.Entries), err)
	}
}

// TestEnrich_ARequestIsWrittenOnlyAsItCanBeRead (AD16): a request over what
// ReadRequest takes is refused and none of it written, and one under
// another schema is not read.
func TestEnrich_ARequestIsWrittenOnlyAsItCanBeRead(t *testing.T) {
	var b bytes.Buffer
	big := Request{Schema: Schema, Items: []lexicon.Item{{ID: purge, Doc: strings.Repeat("a", MaxFileBytes)}}}
	if err := big.Write(&b); !errors.Is(err, regfile.ErrOverCap) || b.Len() != 0 {
		t.Errorf("a request over the cap: %v and %d bytes written; want it refused", err, b.Len())
	}
	p := filepath.Join(t.TempDir(), "r.json")
	if err := os.WriteFile(p, []byte(`{"schema":2,"ask":"a","items":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, err := ReadRequest(p); err == nil || !strings.Contains(err.Error(), "r.json") || !strings.Contains(err.Error(), "schema 2") {
		t.Errorf("a request under another schema reads as %+v, %v", r, err)
	}
}

// TestEnrich_NoHookReachesIt (AD16): no package under internal imports
// this one, so nothing a hook runs does; a command a person types is the
// one that may. And neither this package nor the lexicon imports a way to a
// network or a process.
func TestEnrich_NoHookReachesIt(t *testing.T) {
	const self = "github.com/altrace-dev-role/rashomon/internal/graph/enrich"
	read, own := 0, 0
	err := filepath.WalkDir(filepath.Join("..", ".."), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "testdata") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		read++
		dir := filepath.Base(filepath.Dir(p))
		mine := dir == "enrich" || dir == "lexicon"
		if mine {
			own++
		}
		for _, im := range f.Imports {
			path, _ := strconv.Unquote(im.Path.Value)
			if path == self {
				t.Errorf("%s imports %s", p, self)
			}
			if mine && (path == "net" || strings.HasPrefix(path, "net/") || path == "os/exec" || path == "syscall" || path == "plugin") {
				t.Errorf("%s imports %s", p, path)
			}
		}
		return nil
	})
	if err != nil || read < 100 || own < 2 {
		t.Fatalf("read %d files, %d of these two packages, %v", read, own, err)
	}
}
