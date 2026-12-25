package scip

import (
	"errors"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

const useFile = "packages/api/src/use.ts"

// TestW11H1_AUseSpelledOtherwiseIsNotProven: the index has no text of the file,
// so a name changed since for one as long moves none of its places. The use is
// then written by name, and what stands there now is kept as treesit read it.
// Of two calls the first changed, the second still proves the edge. Break:
// prove a use whatever its place spells; drop each call treesit read by name;
// keep the first edge of its ends, by name, over the proven one.
func TestW11H1_AUseSpelledOtherwiseIsNotProven(t *testing.T) {
	const byName = "f:api/src/use.ts calls api:func:src/store.open algorithmic argc=1 line=7"
	root, files := fixture(t, fixtureDocs(), map[string]string{useFile: strings.Replace(useTS, "open('top')", "size('top')", 1)})
	recs, refused := extract(t, root, files)
	if got := edges(recs, graph.Calls); len(refused) > 0 || !strings.Contains(got, byName) || strings.Contains(got, "use.ts calls api:func:src/store.open proven") {
		t.Errorf("a call changed for another: refused %v, calls:\n%s\nwant %q", refused, got, byName)
	}

	// A use that is no call.
	root, files = fixture(t, fixtureDocs(), map[string]string{useFile: strings.Replace(useTS, "return open", "return size", 1)})
	recs, refused = extract(t, root, files)
	const refers = "api:func:src/use.run references api:func:src/store.open algorithmic line=5"
	if got := edges(recs, graph.References); len(refused) > 0 || !strings.Contains(got, refers) {
		t.Errorf("a reference changed for another: refused %v, references:\n%s\nwant %q", refused, got, refers)
	}

	// The call that stands there now is one treesit can bind.
	docs := fixtureDocs()
	d := docs[useFile]
	d.src += "function shut(s: string) {}\n"
	d.occs = append(d.occs, named{"shut", 0, mUse + "shut().", true})
	docs[useFile] = d
	root, files = fixture(t, docs, map[string]string{useFile: strings.Replace(d.src, "open('top')", "shut('top')", 1)})
	recs, refused = extract(t, root, files)
	const now = "f:api/src/use.ts calls api:func:src/use.shut algorithmic argc=1 line=7"
	if got := edges(recs, graph.Calls); len(refused) > 0 || !strings.Contains(got, byName) || !strings.Contains(got, now) {
		t.Errorf("a call changed for one of the file: refused %v, calls:\n%s\nwant %q and %q", refused, got, byName, now)
	}

	// Two calls of one function, the first of them changed.
	docs = fixtureDocs()
	d = docs[useFile]
	d.src += "open('end')\n"
	d.occs = append(d.occs, named{"open", 4, mStore + "open().", false})
	docs[useFile] = d
	root, files = fixture(t, docs, map[string]string{useFile: strings.Replace(d.src, "open('top')", "size('top')", 1)})
	recs, _ = extract(t, root, files)
	const second = "f:api/src/use.ts calls api:func:src/store.open proven argc=1 line=8"
	if got := edges(recs, graph.Calls); !strings.Contains(got, second) || strings.Contains(got, byName) {
		t.Errorf("the second call stands: calls:\n%s\nwant %q", got, second)
	}
}

// TestW11H1_AnImportOfAnotherFileIsNotProven: a path in the source is followed,
// so one changed since for a path as long is no proof of the import, and each
// way to write the path of the file is. Break: prove an import whatever its
// place spells.
func TestW11H1_AnImportOfAnotherFileIsNotProven(t *testing.T) {
	root, files := fixture(t, fixtureDocs(), map[string]string{useFile: strings.Replace(useTS, "./store", "./other", 1)})
	recs, _ := extract(t, root, files)
	if got := edges(recs, graph.Imports); strings.Contains(got, "use.ts imports api:mod:src/store proven") {
		t.Errorf("an import of ./other proves one of ./store:\n%s", got)
	}
	for _, c := range []struct {
		text, rel string
		want      bool
	}{
		{"'./store'", "a/src/store.ts", true}, {`"./store.js"`, "a/src/store.ts", true}, {"'./store.ts'", "a/src/store.ts", true},
		{"'./store'", "a/src/store.d.ts", true}, {"'./store'", "a/src/store/index.ts", true}, {"'.'", "a/src/index.ts", true},
		{"'..'", "a/index.ts", true}, {"'../lib/x.y'", "a/lib/x.y.ts", true}, {"'api'", "b/src/index.ts", true}, {"ns", "a/src/store.ts", true},
		{"'./stork'", "a/src/store.ts", false}, {"'../store'", "a/src/store.ts", false}, {"'.'", "a/src/store.ts", false},
	} {
		s := newSource(document{path: "a/src/use.ts"}, c.text, nil)
		if got := s.names(c.rel, 0, len(c.text)); got != c.want {
			t.Errorf("%s names %s: %v, want %v", c.text, c.rel, got, c.want)
		}
	}
}

// TestW11H1_WhatSpellsASymbol: a class made is spelled for its constructor, an
// accessor and a private member without their marks, and a name of the file's
// own for a symbol is by name but where the index kept the text.
func TestW11H1_WhatSpellsASymbol(t *testing.T) {
	for _, c := range []struct {
		text, symbol string
		want         bool
	}{
		{"open", mStore + "open().", true}, {"Store", mStore + "Store#`<constructor>`().", true},
		{"Store", mStore + "Store#`<init>`().", true}, {"size", mStore + "Store#`<get>size`().", true},
		{"#db", mStore + "Store#`#db`.", true}, {"'db'", mStore + "Store#db.", true},
		{"shut", mStore + "open().", false}, {"Store", mStore + "Store#open().", false}, {"open", "no symbol", false},
	} {
		s := newSource(document{}, c.text, nil)
		if got := s.spells(c.symbol, 0, len(c.text)); got != c.want {
			t.Errorf("%s for %s: %v, want %v", c.text, c.symbol, got, c.want)
		}
	}
	docs := fixtureDocs()
	d := docs[useFile]
	d.src = strings.NewReplacer("open, ", "open as o, ", "open(", "o(", "return open", "return o").Replace(useTS)
	d.text = d.src
	d.occs = []named{{"open", 0, mStore + "open().", false}, {"run", 0, mUse + "run().", true}, {"o(", 0, mStore + "open().", false}}
	docs[useFile] = d
	root, files := fixture(t, docs, map[string]string{useFile: d.src})
	recs, refused := extract(t, root, files)
	if got := edges(recs, graph.References); len(refused) > 0 || !strings.Contains(got, "use.ts references api:func:src/store.open proven") {
		t.Errorf("the text the index kept: refused %v, references:\n%s", refused, got)
	}
}

// TestW11M19_AFileUnchangedIsNotStale: a dotted namespace, which a compiler has
// a place for each part of; a Java constructor, spelled as its class; and a byte
// order mark, which no document counts. Break: hold a dotted name against its
// place whole; take <init> as it is written; count the mark, or hold the text an
// index kept against a file that has one.
func TestW11M19_AFileUnchangedIsNotStale(t *testing.T) {
	const ns = "namespace A.B {\n  export function f() {}\n}\n"
	docs := fixtureDocs()
	docs["packages/api/src/ns.ts"] = docSpec{src: ns, module: pkg + "src/`ns.ts`/", occs: []named{ // the first f is of function
		{"A", 0, pkg + "src/`ns.ts`/A/", true}, {"B", 0, pkg + "src/`ns.ts`/A/B/", true}, {"f", 1, pkg + "src/`ns.ts`/A/B/f().", true}}}
	root, files := fixture(t, docs, map[string]string{"packages/api/src/ns.ts": ns})
	recs, refused := extract(t, root, files)
	proven := 0
	for _, r := range recs {
		if r.Node != nil && strings.Contains(string(r.Node.ID), "src/ns.A.B") && r.Node.Tier == graph.Proven {
			proven++
		}
	}
	if len(refused) > 0 || proven != 2 {
		t.Errorf("a dotted namespace: refused %v, %d of its declarations proven, want both", refused, proven)
	}

	for _, text := range []string{"", useTS, bom + useTS} {
		docs := fixtureDocs()
		d := docs[useFile]
		d.text = text
		docs[useFile] = d
		root, files := fixture(t, docs, map[string]string{useFile: bom + useTS})
		recs, refused := extract(t, root, files)
		if got := edges(recs, uses...); len(refused) > 0 || got != sorted(wantUses) {
			t.Errorf("a byte order mark, the index's text %.12q: refused %v, uses:\n%s", text, refused, got)
		}
	}

	const java, own = "class Store {\n  Store(int a) {}\n}\n", "scip-java maven a 1 Store#"
	at := repo(t, map[string]string{"pom.xml": "<project/>", "Store.java": java, Sidecar: string(encodeIndex(t, map[string]docSpec{
		"Store.java": {src: java, module: "scip-java maven a 1 `Store.java`/", occs: []named{
			{"Store", 0, own, true}, {"Store", 1, own + "`<init>`().", true}}}}))})
	recs, err := Resolver{treesit.Resolver{Of: "java", Units: []string{"."}}}.Extract(at, []string{"Store.java"}, rev)
	if err != nil {
		t.Errorf("a Java constructor: %v", err)
	}
	for _, r := range recs {
		if r.Node != nil && strings.Contains(string(r.Node.ID), "Store.Store") && r.Node.Tier != graph.Proven {
			t.Errorf("%s is %s, want proven", r.Node.ID, r.Node.Tier)
		}
	}
}

// oneLine is a file of one line, n functions and a call of each, and its index:
// the bundle a build writes.
func oneLine(n int) (src string, index []byte) {
	var b strings.Builder
	doc := bytesField(docPath, []byte("a.js"))
	place := func(name string, role int) {
		at := b.Len()
		b.WriteString(name)
		doc = append(doc, bytesField(docOccurrences, slices.Concat(
			bytesField(occRange, slices.Concat(varint(0), varint(uint64(at)), varint(uint64(b.Len())))),
			bytesField(occSymbol, []byte("s npm a 1 `a.js`/"+name+"().")), numField(occRoles, role)))...)
	}
	names := make([]string, n)
	for i := range names {
		names[i] = "f" + string([]rune{rune('a' + i/17576%26), rune('a' + i/676%26), rune('a' + i/26%26), rune('a' + i%26)})
		b.WriteString("function ")
		place(names[i], roleDefinition)
		b.WriteString("(){}")
	}
	for _, name := range names {
		place(name, 0)
		b.WriteString("();")
	}
	return b.String(), bytesField(indexDocuments, doc)
}

// TestW11M18_OneLineIsReadOnce: each place of a line, and each declaration on
// it, is found without reading the line again from its start, nor every
// declaration of the file. Break: count each place from the start of its line,
// or look for the declaration around it among all of them.
func TestW11M18_OneLineIsReadOnce(t *testing.T) {
	const n = 20000 // read once, well under a second; read from its start each time, a minute
	src, index := oneLine(n)
	if len(src) > maxSourceBytes {
		t.Fatalf("premise: %d bytes are over what is read", len(src))
	}
	root := repo(t, map[string]string{"package.json": "{}", "a.js": src, Sidecar: string(index)})
	start := time.Now()
	recs, err := Resolver{treesit.Resolver{Of: "ts", Units: []string{"."}}}.Extract(root, []string{"a.js"}, rev)
	if took := time.Since(start); err != nil || took > 15*time.Second {
		t.Errorf("%d places on one line: %v, in %v", 2*n, err, took)
	}
	if calls := strings.Count(edges(recs, graph.Calls), " proven"); calls != n {
		t.Errorf("%d calls proven, want %d", calls, n)
	}
}

// TestW11M18_APlaceIsTheOneCountedFromTheStart: with places of a long line kept,
// each column is the byte a count from the start of the line gives, a column
// inside a character and one past the line none, in each encoding.
func TestW11M18_APlaceIsTheOneCountedFromTheStart(t *testing.T) {
	line := strings.Repeat("aé😀b\t漢", 200)
	for _, enc := range []int{0, encUTF32} {
		s := newSource(document{enc: enc}, "x\n"+line+"\ny", nil)
		want := map[int]int{}
		col := 0
		for i, c := range line + "\n" {
			want[col] = 2 + i
			if col++; c > 0xffff && enc != encUTF32 {
				col++
			}
		}
		want[col] = 2 + len(line) + 1
		for c := -1; c <= col+3; c++ {
			at, ok := s.offset(1, c)
			if w, in := want[c]; ok != in || ok && at != w {
				t.Fatalf("encoding %d, column %d: %d %v, want %d %v", enc, c, at, ok, w, in)
			}
		}
		if len(s.marks[1]) < len(line)/markEvery/2 {
			t.Errorf("%d places kept of a line of %d bytes", len(s.marks[1]), len(line))
		}
	}
}

// TestW11M18_ALongSymbolIsNone: a symbol over the bound is one of its document
// alone, and the longest under it is read.
func TestW11M18_ALongSymbolIsNone(t *testing.T) {
	for _, c := range []struct {
		size int
		want bool
	}{{maxSymbolBytes, false}, {maxSymbolBytes + 1, true}} {
		symbol := strings.Repeat("s", c.size)
		o, err := parseOccurrence(slices.Concat(bytesField(occRange, []byte{0, 0, 1}), bytesField(occSymbol, []byte(symbol))))
		if err != nil || local(o.symbol) != c.want || !c.want && o.symbol != symbol {
			t.Errorf("a symbol of %d bytes: %.12q %v, want it a local one: %v", c.size, o.symbol, err, c.want)
		}
	}
}

// TestW11L11_ARangeStopsPastFourNumbers: a range of more is refused at the
// fifth, packed or one field each, and takes no memory for the rest. Break: read
// every number and count them after.
func TestW11L11_ARangeStopsPastFourNumbers(t *testing.T) {
	b := bytesField(occRange, make([]byte, 8<<20))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := parseOccurrence(b)
	runtime.ReadMemStats(&after)
	if took := after.TotalAlloc - before.TotalAlloc; !errors.Is(err, errWire) || took > 1<<20 {
		t.Errorf("8 MiB of numbers: %v, and %d bytes taken", err, took)
	}
	one := numField(occRange, 0)
	for n, want := range map[int]bool{2: false, 3: true, 4: true, 5: false} {
		if _, err := parseOccurrence(slices.Repeat(one, n)); (err == nil) != want {
			t.Errorf("%d numbers, a field each: %v, want it read: %v", n, err, want)
		}
		if _, err := parseOccurrence(bytesField(occRange, make([]byte, n))); (err == nil) != want {
			t.Errorf("%d numbers packed: %v, want it read: %v", n, err, want)
		}
	}
}

// TestW11_AroundIsTheSmallest: treesit's answer for a byte is the smallest
// declaration a search of them all finds, asked in any order.
func TestW11_AroundIsTheSmallest(t *testing.T) {
	f, err := treesit.Scan("a.ts", []byte(storeTS))
	if err != nil {
		t.Fatal(err)
	}
	around := treesit.Around(f.Decls)
	for i := len(storeTS); i >= -1; i-- { // backwards, out of the order a file is swept in
		var best treesit.Decl
		found := false
		for _, d := range f.Decls {
			if d.From <= i && i < d.To && (!found || d.To-d.From < best.To-best.From) {
				best, found = d, true
			}
		}
		if got, ok := around(i); ok != found || got.Qual != best.Qual {
			t.Errorf("byte %d: %q %v, want %q %v", i, got.Qual, ok, best.Qual, found)
		}
	}
}
