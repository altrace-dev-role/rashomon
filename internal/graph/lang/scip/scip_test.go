package scip

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/figure"
	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/engine"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

var _ interface {
	lang.Resolver
	lang.Versioned
	lang.Named
	lang.Stated
} = Resolver{}

const wantUses = `api:func:src/store.open calls api:class:src/store.Store proven argc=1 line=10
api:func:src/store.open references api:class:src/store.Store proven line=9
api:func:src/use.run calls api:func:src/store.open proven argc=2 line=3
api:func:src/use.run calls api:method:src/store.Store.write proven argc=1 line=3
api:func:src/use.run may_call api:method:src/store.Store.write algorithmic argc=1 line=4
api:func:src/use.run references api:func:src/store.open proven line=5
api:func:src/use.run references api:type:src/store.Sink proven line=2
api:class:src/store.Store references api:type:src/store.Sink proven line=4
api:class:src/store.Store resolves_to api:type:src/store.Sink proven
api:method:src/store.Store.size references api:class:src/store.Store proven line=7
f:api/src/use.ts calls api:func:src/store.open proven argc=1 line=7
f:api/src/use.ts references api:func:src/store.open proven line=1
f:api/src/use.ts references api:type:src/store.Sink proven line=1
f:web/src/page.ts references api:func:src/store.open proven line=1
web:func:src/page.page calls api:func:src/store.open proven line=2`

var uses = []graph.Pred{graph.Calls, graph.MayCall, graph.References, graph.ResolvesTo}

func sorted(s string) string {
	l := strings.Split(s, "\n")
	slices.Sort(l)
	return strings.Join(l, "\n")
}

// TestExtract_ProvesWhatTheIndexConfirms is AC-M6.1: of a TypeScript
// repository with an index beside it, the declarations and the uses the
// compiler bound are proven, under units by the nearest manifest, and one
// file's use of another package's symbol joins the two.
func TestExtract_ProvesWhatTheIndexConfirms(t *testing.T) {
	root, files := fixture(t, fixtureDocs(), nil)
	recs, refused := extract(t, root, files)
	if len(refused) > 0 {
		t.Fatalf("refused %v", refused)
	}
	if got := edges(recs, uses...); got != sorted(wantUses) {
		t.Errorf("uses:\n%s\nwant:\n%s", got, sorted(wantUses))
	}
	for _, r := range recs {
		switch {
		case r.Node != nil && (r.Node.Tier != graph.Proven || r.Node.Conf != 1 || r.Node.Prov.Extractor != provExtractor || r.Node.Prov.Version != provVersion):
			t.Errorf("node %s is %s at %v by %v, want proven by the index", r.Node.ID, r.Node.Tier, r.Node.Conf, r.Node.Prov)
		case r.Edge != nil && (r.Edge.Pred == graph.Declares || r.Edge.Pred == graph.Contains) && r.Edge.Tier != graph.Proven:
			t.Errorf("edge %s is %s, want proven", r.Edge.Key(), r.Edge.Tier)
		}
	}
	want := "f:api/src/use.ts imports api:mod:src/store proven\nf:web/src/page.ts imports unit:ts:packages/api algorithmic"
	if got := edges(recs, graph.Imports); got != want {
		t.Errorf("imports:\n%s\nwant:\n%s", got, want)
	}
	b, err := json.Marshal(recs)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "SECRETWORD") {
		t.Error("a record holds the documentation the index keeps of a symbol")
	}
}

// TestExtract_ReadsEachFormOfAPlace: a range as numbers or as a message,
// counted in bytes, in UTF-16 or in characters, is one place.
func TestExtract_ReadsEachFormOfAPlace(t *testing.T) {
	for _, enc := range []int{0, encUTF8, 2, encUTF32} {
		for _, typed := range []bool{false, true} {
			docs := fixtureDocs()
			for rel, d := range docs {
				d.enc, d.typed = enc, typed
				docs[rel] = d
			}
			root, files := fixture(t, docs, nil)
			recs, refused := extract(t, root, files)
			if got := edges(recs, uses...); got != sorted(wantUses) || len(refused) > 0 {
				t.Errorf("encoding %d, typed %v: refused %v, uses:\n%s", enc, typed, refused, got)
			}
		}
	}
}

// TestExtract_AFileNewerThanTheIndex: a file edited since the index was
// written is read by breadth and named, whatever the edit was. What other
// files call in it is still theirs to call: the edge stays, by name, and is
// no longer proven. A use the file itself holds is not known, and the
// refusal says so.
func TestExtract_AFileNewerThanTheIndex(t *testing.T) {
	const store = "packages/api/src/store.ts"
	for _, c := range []struct{ name, body string }{
		{"a line put before", "// note\n" + storeTS},
		{"a declaration put after", storeTS + "export function late() {}\n"},
		{"a name changed", strings.Replace(storeTS, "size()", "sizes()", 1)},
		{"a name changed for one as long", strings.Replace(storeTS, "size()", "made()", 1)},
		{"a name made longer at its end", strings.Replace(storeTS, "new Store(", "new Stores(", 1)},
	} {
		root, files := fixture(t, fixtureDocs(), map[string]string{store: c.body})
		recs, refused := extract(t, root, files)
		if len(refused) != 1 || refused[0].Path != store || refused[0].Reason != staleReason {
			t.Errorf("%s: refused %v, want the file named", c.name, refused)
		}
		got := edges(recs, uses...)
		for _, want := range []string{
			"api:func:src/use.run calls api:func:src/store.open algorithmic argc=2 line=3",
			"api:func:src/use.run calls api:method:src/store.Store.write algorithmic argc=1 line=3",
			"api:func:src/use.run may_call api:method:src/store.Store.write algorithmic argc=1 line=4"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: no edge %q in\n%s", c.name, want, got)
			}
		}
		if strings.Contains(got, "store.open calls") || strings.Contains(got, "Store resolves_to api:type:src/store.Sink proven") {
			t.Errorf("%s: an edge out of the edited file stands proven:\n%s", c.name, got)
		}
		for _, r := range recs {
			if n := r.Node; n != nil && strings.Contains(string(n.ID), "src/store") && n.Tier == graph.Proven {
				t.Errorf("%s: %s of the edited file is proven", c.name, n.ID)
			}
			if e := r.Edge; e != nil && (e.Pred == graph.Calls || e.Pred == graph.MayCall || e.Pred == graph.References) && strings.Contains(string(e.Src), "src/store") {
				t.Errorf("%s: %s is a use read out of the edited file", c.name, e.Key())
			}
		}
	}
}

// TestUses_ACountOverAnIndex (PF-PL7, PF-PL11): over files an index
// describes as they stand, both counts of a function's and a type's uses
// are known. Once one of the files has changed, a count is at least what
// the others hold, and that file is the one gap, counted once.
func TestUses_ACountOverAnIndex(t *testing.T) {
	const store = "packages/api/src/store.ts"
	impact := func(body map[string]string, name string) engine.Blast {
		root, files := fixture(t, fixtureDocs(), body)
		recs, refused := extract(t, root, files)
		s := graph.NewStore()
		for _, r := range recs {
			if r.Node != nil {
				s.AssertNode(*r.Node)
			} else {
				s.AssertEdge(*r.Edge)
			}
		}
		b, err := engine.Impact(s, graph.Header{Refused: len(refused), RefusedFiles: refused}, rev, name,
			engine.ImpactOptions{Uses: Resolver{}.Uses(), Bound: engine.Bound{Depth: 3, Nodes: 9}})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// The function run, the file it is in, and the function page and its
	// file in another package.
	known := figure.Figure{Proven: 4, Inclusive: 4, ProvenKnown: true, InclusiveKnown: true}
	if b := impact(nil, "src/store.open"); b.FanIn != known || len(b.Gaps) != 0 {
		t.Errorf("open: FanIn %+v Gaps %+v, want %+v and none", b.FanIn, b.Gaps, known)
	}
	if b := impact(nil, "src/store.Store"); b.FanIn.Inclusive == 0 || !b.FanIn.InclusiveKnown || b.FanIn.Truncated {
		t.Errorf("the class: FanIn %+v, want its uses, all of them", b.FanIn)
	}
	b := impact(map[string]string{store: "// note\n" + storeTS}, "src/store.open")
	if b.FanIn.Inclusive != 4 || !b.FanIn.Truncated || len(b.Gaps) != 1 || b.Gaps[0].Why != engine.Refused || b.Gaps[0].Files != 1 {
		t.Errorf("one file changed: FanIn %+v Gaps %+v, want at least 4 and the one file refused", b.FanIn, b.Gaps)
	}
	for _, u := range (Resolver{}).Uses() {
		if u.Carried.Has(graph.MayCall) != u.Whole.Has(graph.MayCall) {
			t.Errorf("%q: possible calls rest on every implementer the index names, and Uses says otherwise", u.Extractor)
		}
	}
}

// TestExtract_ContentTheIndexKept: where the index holds the file's text,
// the text decides alone, an edit no name shows included.
func TestExtract_ContentTheIndexKept(t *testing.T) {
	docs := fixtureDocs()
	d := docs["packages/api/src/use.ts"]
	d.text = d.src
	docs["packages/api/src/use.ts"] = d
	root, files := fixture(t, docs, nil)
	if _, refused := extract(t, root, files); len(refused) > 0 {
		t.Errorf("the same text is refused: %v", refused)
	}
	root, files = fixture(t, docs, map[string]string{"packages/api/src/use.ts": useTS + "\nopen('again')\n"})
	if _, refused := extract(t, root, files); len(refused) != 1 {
		t.Errorf("another text is refused as %v, want the file", refused)
	}
}

// TestExtract_WithNoIndexIsBreadth: a repository with none is what the
// structural reader says of it, and so is each file an index leaves out.
func TestExtract_WithNoIndexIsBreadth(t *testing.T) {
	root, files := fixture(t, nil, nil)
	got, refused := extract(t, root, files)
	want, err := resolver().Resolver.Extract(root, files, rev)
	if err != nil || len(refused) > 0 {
		t.Fatal(err, refused)
	}
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Errorf("records:\n%s\nwant:\n%s", g, w)
	}
	docs := fixtureDocs()
	delete(docs, "packages/api/src/use.ts")
	root, files = fixture(t, docs, nil)
	got, refused = extract(t, root, files)
	var of []string
	for _, e := range strings.Split(edges(got, uses...), "\n") {
		if strings.HasPrefix(e, "api:func:src/use.run ") || strings.HasPrefix(e, "f:api/src/use.ts ") {
			of = append(of, e)
		}
	}
	byName := []string{"api:func:src/use.run calls api:func:src/store.open algorithmic argc=2 line=3",
		"f:api/src/use.ts calls api:func:src/store.open algorithmic argc=1 line=7"}
	if !slices.Equal(of, byName) || len(refused) > 0 {
		t.Errorf("a file the index leaves out: refused %v, its uses:\n%s\nwant its calls by name:\n%s",
			refused, strings.Join(of, "\n"), strings.Join(byName, "\n"))
	}
}

// TestExtract_AFileInNoUnit has no record, so the index adds none of it,
// and what it calls is called by nothing here.
func TestExtract_AFileInNoUnit(t *testing.T) {
	root, files := fixture(t, fixtureDocs(), nil)
	r := resolver()
	r.Units = []string{"packages/api"}
	recs, err := r.Extract(root, files, rev)
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range recs {
		if e := rec.Edge; e != nil && (e.Src == "" || strings.Contains(e.Key(), "packages/web")) {
			t.Errorf("edge %q %s %q of a file in no unit", e.Src, e.Pred, e.Dst)
		}
	}
}

// TestExtract_AnIndexThatDoesNotRead is named, and the repository is read
// by breadth.
func TestExtract_AnIndexThatDoesNotRead(t *testing.T) {
	root, files := fixture(t, fixtureDocs(), nil)
	p := filepath.Join(root, Sidecar)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b[:len(b)-3], 0o600); err != nil {
		t.Fatal(err)
	}
	recs, refused := extract(t, root, files)
	if len(refused) != 1 || refused[0].Path != Sidecar || refused[0].Reason == "" {
		t.Errorf("refused %v, want the index", refused)
	}
	if e := edges(recs, uses...); strings.Contains(e, " proven") || edges(recs, graph.Declares) == "" {
		t.Errorf("an index that does not read proved a use, or took the declarations with it; uses:\n%s", e)
	}
}

// TestExtract_AnIndexInAPackage: an index in a package's directory names
// its files from there and stands before the one at the root; a document
// outside the directory is none of it.
func TestExtract_AnIndexInAPackage(t *testing.T) {
	docs := fixtureDocs()
	page := docs["packages/web/src/page.ts"]
	delete(docs, "packages/web/src/page.ts")
	root, files := fixture(t, docs, nil)
	out := page
	out.path = "../api/src/use.ts"
	own := encodeIndex(t, map[string]docSpec{"src/page.ts": page, "x": out})
	if err := os.WriteFile(filepath.Join(root, "packages/web", Sidecar), own, 0o600); err != nil {
		t.Fatal(err)
	}
	recs, refused := extract(t, root, files)
	if got := edges(recs, uses...); got != sorted(wantUses) || len(refused) > 0 {
		t.Errorf("refused %v, uses:\n%s", refused, got)
	}
}

// TestOverlay_NamesWhatTheIndexNames: the overlay of a file being edited
// declares each symbol under the id the index gave it, at the edit's
// revision, and carries no call, so the index's calls stand.
func TestOverlay_NamesWhatTheIndexNames(t *testing.T) {
	root, files := fixture(t, fixtureDocs(), nil)
	recs, _ := extract(t, root, files)
	r := resolver()
	over, err := r.Overlay("packages/api/src/store.ts", []byte(storeTS+"export function late() {}\n"), rev, 1)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(recs []graph.Record) []string {
		var out []string
		for _, r := range recs {
			if r.Edge != nil && r.Edge.Pred == graph.Declares && r.Edge.Src == "file:packages/api/src/store.ts" {
				out = append(out, string(r.Edge.Dst))
			}
		}
		slices.Sort(out)
		return out
	}
	want := append(ids(recs), "sym:ts:packages/api:func:src/store.late")
	slices.Sort(want)
	if got := ids(over); !slices.Equal(got, want) {
		t.Errorf("the overlay declares %v, want %v", got, want)
	}
	if c := r.OverlayCarried(); slices.Contains(c, graph.Calls) || !slices.Contains(c, graph.Declares) {
		t.Errorf("the overlay carries %v", c)
	}
}

// TestParse_NeverPanics: an index cut at any byte, or with any byte of it
// changed, reads or is refused.
func TestParse_NeverPanics(t *testing.T) {
	b := encodeIndex(t, fixtureDocs())
	for i := range b {
		_, _ = parseIndex(b[:i], ".")
		c := slices.Clone(b)
		c[i] ^= 0xff
		_, _ = parseIndex(c, ".")
	}
}

// TestDescriptors_Spelling: the parts of a symbol's name, and what is none.
func TestDescriptors_Spelling(t *testing.T) {
	for _, c := range []struct{ symbol, want string }{
		{"s npm p 1 src/`a.ts`/A#b().", "src/ a.ts/ A# b("},
		{"s npm . . `a``b`#c.", "a`b# c."},
		{"s a  b . v x#[T]", "x# T["},
		{"s m p v f(+1).(q)", "f( q)"},
		{"s m p v k0:", "k0:"},
		{"s m p v m!", "m!"},
		{"s m p v ", ""},
		{"s m p", ""},
		{"s m p v a", ""},
		{"s m p v `a", ""},
		{"s m p v a(", ""},
	} {
		var got []string
		ds, ok := descriptors(c.symbol)
		for _, d := range ds {
			got = append(got, d.name+string(d.kind))
		}
		if g := strings.Join(got, " "); ok != (c.want != "") || ok && g != c.want {
			t.Errorf("%q: %q %v, want %q", c.symbol, g, ok, c.want)
		}
	}
}

// TestProducer_ChangesWithEitherReader: the string names this package's
// version and treesit's, since the records hold both, so an index an older
// version of either wrote reads as an older reader's. Break: state this
// package's alone.
func TestProducer_ChangesWithEitherReader(t *testing.T) {
	got := Resolver{}.Producer()
	for _, want := range []string{provExtractor + "/" + provVersion, treesit.Resolver{}.Producer()} {
		if !strings.Contains(got, want) {
			t.Errorf("Producer = %q; want it to name %q", got, want)
		}
	}
}
