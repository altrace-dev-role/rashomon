package scip

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

// The fixture is a repository of two packages and the index an indexer
// writes of it, encoded here field by field as scip.proto has it.
const (
	storeTS = `export interface Sink {
  write(row: string): void;
}
export class Store implements Sink {
  constructor(private db: string) {}
  write(row: string): void {}
  size() { return this.db.length }
}
export function open(name: string, opts?: object): Store {
  return new Store(name)
}
`
	useTS = `import { open, Sink } from './store'
export function run(s: Sink) {
  const st = open('é😀', {}); st.write('x')
  s.write(/* , */ 'y')
  return open
}
open('top')
`
	pageTS = `import { open } from 'api'
export const page = () => open<string>(...args)
`
)

const (
	pkg    = "scip-typescript npm api 1.0.0 "
	mStore = pkg + "src/`store.ts`/"
	mUse   = pkg + "src/`use.ts`/"
	mPage  = "scip-typescript npm web 1.0.0 src/`page.ts`/"
)

// named is one occurrence as a fixture states it: the nth of text in the
// file, from zero.
type named struct {
	text   string
	nth    int
	symbol string
	def    bool
}

func fixtureDocs() map[string]docSpec {
	return map[string]docSpec{
		"packages/api/src/store.ts": {src: storeTS, module: mStore, occs: []named{
			{"Sink", 0, mStore + "Sink#", true}, {"write", 0, mStore + "Sink#write().", true},
			{"Store", 0, mStore + "Store#", true}, {"Sink", 1, mStore + "Sink#", false},
			{"constructor", 0, mStore + "Store#`<constructor>`().", true}, {"db", 0, mStore + "Store#db.", true},
			{"write", 1, mStore + "Store#write().", true}, {"row", 1, "local 4", true},
			{"size", 0, mStore + "Store#size().", true}, {"db", 1, mStore + "Store#db.", false},
			{"length", 0, "scip-typescript npm typescript 5.0.0 lib/`lib.es5.d.ts`/String#length.", false},
			{"open", 0, mStore + "open().", true}, {"name", 0, mStore + "open().(name)", true},
			{"Store", 1, mStore + "Store#", false}, {"Store", 2, mStore + "Store#", false},
			{"name", 1, mStore + "open().(name)", false}},
			impls: [][2]string{{mStore + "Store#", mStore + "Sink#"}, {mStore + "Store#write().", mStore + "Sink#write()."}}},
		"packages/api/src/use.ts": {src: useTS, module: mUse, occs: []named{
			{"open", 0, mStore + "open().", false}, {"Sink", 0, mStore + "Sink#", false}, {"'./store'", 0, mStore, false},
			{"run", 0, mUse + "run().", true}, {"s", 1, mUse + "run().(s)", true}, {"Sink", 1, mStore + "Sink#", false},
			{"st", 2, "local 2", true}, {"open", 1, mStore + "open().", false},
			{"write", 0, mStore + "Store#write().", false}, {"write", 1, mStore + "Sink#write().", false},
			{"open", 2, mStore + "open().", false}, {"open", 3, mStore + "open().", false}}},
		"packages/web/src/page.ts": {src: pageTS, module: mPage, occs: []named{
			{"open", 0, mStore + "open().", false}, {"page", 0, mPage + "page.", true}, {"open", 1, mStore + "open().", false}}},
	}
}

// docSpec is a document of the fixture.
type docSpec struct {
	src, module string
	occs        []named
	impls       [][2]string
	enc         int  // position_encoding, 0 for none stated
	typed       bool // ranges as messages of their own
	text        string
	path        string // relative_path where it is not the file's
}

// The encoder: a varint, and a field of bytes or of a number.
func varint(n uint64) []byte {
	var b []byte
	for n >= 0x80 {
		b = append(b, byte(n)|0x80)
		n >>= 7
	}
	return append(b, byte(n))
}

func bytesField(num int, b []byte) []byte {
	return slices.Concat(varint(uint64(num)<<3|2), varint(uint64(len(b))), b)
}

func numField(num, n int) []byte { return slices.Concat(varint(uint64(num)<<3), varint(uint64(n))) }

func (d docSpec) encode(t *testing.T, rel string) []byte {
	t.Helper()
	if d.path != "" {
		rel = d.path
	}
	out := bytesField(1, []byte(rel))
	out = append(out, bytesField(4, []byte("typescript"))...)
	if d.text != "" {
		out = append(out, bytesField(5, []byte(d.text))...)
	}
	if d.enc != 0 {
		out = append(out, numField(6, d.enc)...)
	}
	occ := func(line, from, to int, symbol string, def bool) {
		var b []byte
		if d.typed {
			b = bytesField(8, slices.Concat(numField(1, line), numField(2, from), numField(3, to)))
		} else {
			b = bytesField(1, slices.Concat(varint(uint64(line)), varint(uint64(from)), varint(uint64(to))))
		}
		b = append(b, bytesField(2, []byte(symbol))...)
		if def {
			b = append(b, numField(3, 1)...)
		}
		out = append(out, bytesField(2, b)...)
	}
	occ(0, 0, 0, d.module, true)
	for _, n := range d.occs {
		at := -1
		for k := 0; k <= n.nth; k++ {
			next := strings.Index(d.src[at+1:], n.text)
			if next < 0 {
				t.Fatalf("%s holds no %q number %d", rel, n.text, n.nth)
			}
			at += 1 + next
		}
		bol := strings.LastIndexByte(d.src[:at], '\n') + 1
		width := func(s string) int {
			switch d.enc {
			case encUTF8:
				return len(s)
			case encUTF32:
				return len([]rune(s))
			}
			return len(utf16.Encode([]rune(s)))
		}
		from := width(d.src[bol:at])
		occ(strings.Count(d.src[:at], "\n"), from, from+width(n.text), n.symbol, n.def)
	}
	for _, im := range d.impls {
		rel := slices.Concat(bytesField(1, []byte(im[1])), numField(3, 1))
		out = append(out, bytesField(3, slices.Concat(bytesField(1, []byte(im[0])),
			bytesField(3, []byte("documentation that says SECRETWORD")), bytesField(4, rel)))...)
	}
	return out
}

// encodeIndex is an index of docs, in the order of their paths.
func encodeIndex(t *testing.T, docs map[string]docSpec) []byte {
	t.Helper()
	out := bytesField(1, bytesField(2, bytesField(1, []byte("scip-typescript"))))
	var rels []string
	for rel := range docs {
		rels = append(rels, rel)
	}
	slices.Sort(rels)
	for _, rel := range rels {
		out = append(out, bytesField(2, docs[rel].encode(t, rel))...)
	}
	return out
}

// repo writes files under a new root.
func repo(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// fixture is the repository on disk with the index at its root, docs what
// the index holds, and edits the files as they stand now where they differ.
func fixture(t *testing.T, docs map[string]docSpec, edits map[string]string) (root string, files []string) {
	t.Helper()
	at := map[string]string{"packages/api/package.json": `{"name":"api"}`, "packages/web/package.json": `{"name":"web"}`}
	for rel, d := range fixtureDocs() {
		at[rel] = d.src
		files = append(files, rel)
	}
	for rel, body := range edits {
		if at[rel] == "" && strings.HasSuffix(rel, ".ts") {
			files = append(files, rel)
		}
		at[rel] = body
	}
	if docs != nil {
		at[Sidecar] = string(encodeIndex(t, docs))
	}
	slices.Sort(files)
	return repo(t, at), files
}

func resolver() Resolver {
	return Resolver{treesit.Resolver{Of: "ts", Units: []string{"packages/api", "packages/web"}}}
}

var rev = graph.RevCommit("c0ffee")

// extract is the records of the fixture, and the files refused.
func extract(t *testing.T, root string, files []string) ([]graph.Record, graph.Refusals) {
	t.Helper()
	recs, err := resolver().Extract(root, files, rev)
	var refused graph.Refusals
	if err != nil {
		var ok bool
		if refused, ok = err.(graph.Refusals); !ok {
			t.Fatal(err)
		}
	}
	return recs, refused
}

// edges is the edges of recs of the predicates preds, one a line, sorted:
// source, predicate, end, tier, and the attributes a call holds.
func edges(recs []graph.Record, preds ...graph.Pred) string {
	short := strings.NewReplacer("sym:ts:packages/", "", "file:packages/", "f:")
	var out []string
	for _, r := range recs {
		if r.Edge == nil || !slices.Contains(preds, r.Edge.Pred) {
			continue
		}
		s := short.Replace(string(r.Edge.Src)) + " " + string(r.Edge.Pred) + " " + short.Replace(string(r.Edge.Dst)) + " " + string(r.Edge.Tier)
		if n, ok := r.Edge.Attrs["argc"]; ok {
			s += " argc=" + n
		}
		if n, ok := r.Edge.Attrs["line"]; ok {
			s += " line=" + n
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}
