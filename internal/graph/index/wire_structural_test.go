package index

import (
	"reflect"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/scip"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang/treesit"
)

// structuralFiles is, for each language only the structural reader covers,
// a file under unit u and the function or method it declares.
var structuralFiles = []struct{ lang, file, text, name string }{
	{"ts", "u/a.ts", "export function total(n: number) {\n  return n\n}\n", "total"},
	{"rust", "u/a.rs", "pub fn total(n: u32) -> u32 {\n    n\n}\n", "total"},
	{"java", "u/A.java", "class A {\n  int total(int n) { return n; }\n}\n", "total"},
	{"php", "u/a.php", "<?php\nfunction total($n) {\n  return $n;\n}\n", "total"},
	{"ruby", "u/a.rb", "def total(n)\n  n\nend\n", "total"},
	{"cpp", "u/a.cc", "int total(int n) {\n  return n;\n}\n", "total"},
}

// TestBuild_EachStructuralLanguageIsIndexed: a unit declared in each
// language is read into the graph: the header names the producer, no file
// is refused, and the file declares its function. Break: leave a
// language out of resolverFor, or drop the units structural copies.
func TestBuild_EachStructuralLanguageIsIndexed(t *testing.T) {
	if got, want := len(structuralFiles), len(treesit.Langs())-1; got != want {
		t.Fatalf("premise: %d languages here, %d read by the structural reader alone", got, want)
	}
	for _, c := range structuralFiles {
		t.Run(c.lang, func(t *testing.T) {
			root := wireRoot(t, map[string]string{c.file: c.text})
			r, err := Build(root, "c1", Config{Units: []Unit{{Path: "u", ModRoot: "u", Lang: c.lang}}})
			if err != nil {
				t.Fatal(err)
			}
			if got, want := r.Header.Producers[c.lang], (scip.Resolver{}).Producer(); got != want || len(r.Refused) != 0 {
				t.Errorf("producer = %q, refused %v; want %q and none", got, r.Refused, want)
			}
			found := false
			for _, e := range r.Store.Out(graph.ID("file:"+c.file), graph.RevCommit("c1"), graph.Declares) {
				n, ok := r.Store.Node(e.Dst, graph.RevCommit("c1"))
				found = found || ok && n.Attrs["name"] == c.name
			}
			if !found {
				t.Errorf("%s declares no %s", c.file, c.name)
			}
		})
	}
}

// TestWire_AStructuralReaderIsTheOneBuildWires: under one root, the
// resolver Wire configures for a language equals the one resolverFor gives
// Build, but for the two disk checks a hook asks in place of Build's file
// list. Break: configure the hook's reader from no configuration, or leave
// Modules unset, so an overlay says nothing of imports.
func TestWire_AStructuralReaderIsTheOneBuildWires(t *testing.T) {
	root := wireRoot(t, map[string]string{ConfigFile: `{"units":[{"path":"u","mod_root":"u","lang":"ts"},{"path":"v","lang":"rust"}]}`,
		"u/package.json": `{"name":"@acme/u"}`, "u/a.ts": "export const a = 1\n"})
	c, err := ReadConfig(root)
	if err != nil {
		t.Fatal(err)
	}
	want, err := resolverFor("ts", c)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := Wire().Claim(root, "u/a.ts")
	if !ok || err != nil {
		t.Fatalf("Claim(u/a.ts) = %v, %v, %v; want the reader", got, ok, err)
	}
	g, ok := got.(scip.Resolver)
	if !ok {
		t.Fatalf("the reader is a %T; want a scip.Resolver", got)
	}
	if g.Modules == nil || !g.Modules("u/a") || g.Modules("u/b") {
		t.Error("Modules does not say which files are there")
	}
	if g.Names["@acme/u"] != "u" {
		t.Errorf("Names = %v; want the unit's package name", g.Names)
	}
	g.Modules, g.Names = nil, nil
	if !reflect.DeepEqual(g, want) {
		t.Errorf("the hook's reader = %+v, Build's = %+v; want them equal but for the disk checks", g, want)
	}
}

// TestWire_ARefusedConfigurationRefusesAStructuralReader: with the
// configuration refused the reader reads nothing and the error names it.
// Break: read a refused configuration as none.
func TestWire_ARefusedConfigurationRefusesAStructuralReader(t *testing.T) {
	r, ok, err := Wire().Claim(wireRefused(t), "u/a.ts")
	if !ok || r != nil || err == nil || !strings.Contains(err.Error(), ConfigFile) {
		t.Errorf("Claim = %v, %v, %v; want no reader and an error naming %s", r, ok, err, ConfigFile)
	}
}
