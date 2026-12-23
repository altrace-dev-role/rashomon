package treesit

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
	"github.com/altrace-dev-role/rashomon/internal/graph/lang"
)

func tree(t *testing.T, files map[string]string) (string, []string) {
	t.Helper()
	root := t.TempDir()
	var names []string
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, rel)
	}
	sort.Strings(names)
	return root, names
}

// claimedBy is the files a resolver claims, as Build's walk hands them over.
func claimedBy(r Resolver, files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool { return !r.Claims("", f) })
}

func edges(recs []graph.Record, preds ...graph.Pred) []string {
	var out []string
	for _, r := range recs {
		if r.Edge != nil && slices.Contains(preds, r.Edge.Pred) {
			out = append(out, string(r.Edge.Src)+" "+string(r.Edge.Pred)+" "+string(r.Edge.Dst))
		}
	}
	sort.Strings(out)
	return out
}

func eq(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n  %s\nwant:\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

var shop = map[string]string{
	"package.json":                 `{"name": "shop", "private": true}`,
	"packages/api/package.json":    `{"name": "@acme/api"}`,
	"packages/api/src/auth.ts":     "import { db } from './db/index.js';\nimport { log } from '@acme/log';\nimport fs from 'fs';\nexport function login(id: string) { db.query('SELECT id FROM users'); }\napp.post('/login', login);\n",
	"packages/api/src/db/index.ts": "import '../auth';\nexport const db = 1;\n",
	"packages/log/package.json":    `{"name": "@acme/log"}`,
	"packages/log/index.ts":        "export function log() {}\n",
	"scripts/x.js":                 "function x() {}\n",
}

// TestExtract_Monorepo: AC-M6.2 and the unit rule. A unit is the directory
// of the nearest manifest; a relative import ends at the module the other
// file declares, a workspace package's at its unit, and an import of
// neither writes nothing.
func TestExtract_Monorepo(t *testing.T) {
	root, files := tree(t, shop)
	r := Resolver{Of: "ts", Units: []string{".", "packages/api", "packages/log"}}
	recs, err := r.Extract(root, claimedBy(r, files), graph.RevCommit("C1"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "contains", edges(recs, graph.Contains), []string{
		"unit:ts:. contains file:scripts/x.js",
		"unit:ts:packages/api contains file:packages/api/src/auth.ts",
		"unit:ts:packages/api contains file:packages/api/src/db/index.ts",
		"unit:ts:packages/log contains file:packages/log/index.ts",
	})
	eq(t, "imports", edges(recs, graph.Imports), []string{
		"file:packages/api/src/auth.ts imports sym:ts:packages/api:mod:src/db",
		"file:packages/api/src/auth.ts imports unit:ts:packages/log",
		"file:packages/api/src/db/index.ts imports sym:ts:packages/api:mod:src/auth",
	})
	eq(t, "declares", edges(recs, graph.Declares), []string{
		"file:packages/api/src/auth.ts declares sym:ts:packages/api:func:src/auth.login",
		"file:packages/api/src/auth.ts declares sym:ts:packages/api:mod:src/auth",
		"file:packages/api/src/db/index.ts declares sym:ts:packages/api:const:src/db.db",
		"file:packages/api/src/db/index.ts declares sym:ts:packages/api:mod:src/db",
		"file:packages/log/index.ts declares sym:ts:packages/log:func:index.log",
		"file:packages/log/index.ts declares sym:ts:packages/log:mod:index",
		"file:scripts/x.js declares sym:ts:.:func:scripts/x.x",
		"file:scripts/x.js declares sym:ts:.:mod:scripts/x",
	})
	eq(t, "contracts", edges(recs, graph.Reads, graph.Exposes), []string{
		"file:packages/api/src/auth.ts exposes contract:http:comp:packages/api:POST:/login",
		"sym:ts:packages/api:func:src/auth.login reads tbl:users",
	})
	s := graph.NewStore()
	for _, rec := range recs {
		switch {
		case rec.Node != nil:
			s.AssertNode(*rec.Node)
		case rec.Edge != nil:
			s.AssertEdge(*rec.Edge)
		}
	}
	for _, e := range s.Edges(graph.RevCommit("C1")) {
		if !graph.IsPredicate(e.Pred) || e.Tier != graph.Algorithmic {
			t.Errorf("%s: tier %s, want algorithmic and a predicate of the vocabulary", e.Key(), e.Tier)
		}
		if e.Certain == (e.Pred == graph.Exposes) {
			t.Errorf("%s: certain %v; only a route read by its call's shape is not", e.Key(), e.Certain)
		}
	}
	n, ok := s.Node("sym:ts:packages/api:func:src/auth.login", graph.RevCommit("C1"))
	if !ok || n.Attrs["name"] != "login" || n.Attrs["symkind"] != "func" || n.Attrs["line"] != "4" || n.Attrs["end"] != "4" ||
		n.Attrs["sig"] != "(id)" || n.Attrs["arity_min"] != "1" || n.Attrs["arity_max"] != "1" {
		t.Errorf("login's node: %+v", n)
	}
	if f, _ := s.Node("file:scripts/x.js", graph.RevCommit("C1")); f.Attrs["digest"] != graph.ContentDigest([]byte(shop["scripts/x.js"])) || f.Attrs["lang"] != "ts" {
		t.Errorf("file node: %+v", f)
	}
}

// TestOverlay_SameIdsAsExtract: an overlay replaces the symbols the index
// holds for a file and never duplicates one; it reads no file, so it says
// nothing of imports unless its caller gave it the module check, and it
// carries exactly what it says.
func TestOverlay_SameIdsAsExtract(t *testing.T) {
	root, files := tree(t, shop)
	r := Resolver{Of: "ts", Units: []string{".", "packages/api", "packages/log"}}
	const rel = "packages/api/src/auth.ts"
	recs, err := r.Extract(root, claimedBy(r, files), graph.RevCommit("C1"))
	if err != nil {
		t.Fatal(err)
	}
	of := func(all []string) []string {
		return slices.DeleteFunc(all, func(e string) bool { return !strings.HasPrefix(e, "file:"+rel+" ") })
	}
	bare, err := r.Overlay(rel, []byte(shop[rel]), graph.RevCommit("C1"), 7)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "declares", edges(bare, graph.Declares), of(edges(recs, graph.Declares)))
	if len(edges(bare, graph.Imports)) != 0 || r.OverlayCarried().String() != "declares" {
		t.Errorf("without a module check the overlay carries %q", r.OverlayCarried())
	}
	r.Modules, r.Names = r.ModulesUnder(root), r.NamesUnder(root)
	full, err := r.Overlay(rel, []byte(shop[rel]), graph.RevCommit("C1"), 7)
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "imports", edges(full, graph.Imports), of(edges(recs, graph.Imports)))
	if r.OverlayCarried().String() != "declares,imports" {
		t.Errorf("with a module check the overlay carries %q", r.OverlayCarried())
	}
	for _, rec := range full {
		if rec.Edge != nil && (rec.Edge.Rev != graph.RevOverlay("C1", 7) || !r.OverlayCarried().Has(rec.Edge.Pred)) {
			t.Errorf("%s at %s is not carried", rec.Edge.Key(), rec.Edge.Rev)
		}
	}
	if recs, err := r.Overlay(rel, []byte("function a( {"), graph.RevCommit("C1"), 8); len(recs) != 0 || err == nil {
		t.Errorf("content that does not pair: %d records, %v", len(recs), err)
	}
}

// TestExtract_RefusesAndGoesOn: a file that cannot be read or paired is a
// named gap beside every other file's records.
func TestExtract_RefusesAndGoesOn(t *testing.T) {
	root, files := tree(t, map[string]string{"a.rs": "fn a() {}\n", "b.rs": "fn b() {\n", "Cargo.toml": ""})
	r := Resolver{Of: "rust", Units: []string{"."}}
	recs, err := r.Extract(root, append(claimedBy(r, files), "gone.rs"), graph.RevCommit("C1"))
	var rf graph.Refusals
	if !errors.As(err, &rf) || len(rf) != 2 || rf[0].Path != "b.rs" || rf[0].Line != 1 || rf[1].Path != "gone.rs" || rf[1].Reason == "" {
		t.Fatalf("refusals %v (%v)", rf, err)
	}
	if got := edges(recs, graph.Contains); len(got) != 1 {
		t.Errorf("contains %v, want a.rs alone", got)
	}
}

// TestExtract_ImportsByLanguage: each language's import text ends at the
// module of the file it names.
func TestExtract_ImportsByLanguage(t *testing.T) {
	for _, c := range []struct {
		lang  string
		units []string
		files map[string]string
		want  []string
	}{
		{"py", []string{"."}, map[string]string{"app/__init__.py": "", "app/a.py": "from app import b\nfrom .c.d import x\nimport app.b\nimport os\n", "app/b.py": "", "app/c/d.py": ""},
			[]string{"file:app/a.py imports sym:py:.:mod:app/b", "file:app/a.py imports sym:py:.:mod:app/c/d"}},
		{"rust", []string{"core", "."}, map[string]string{"core/src/lib.rs": "mod db;\nuse crate::db::pool::Pool;\n", "core/src/db/mod.rs": "mod pool;\n", "core/src/db/pool.rs": "use super::super::db;\n"},
			[]string{"file:core/src/db/mod.rs imports sym:rust:core:mod:src/db/pool", "file:core/src/db/pool.rs imports sym:rust:core:mod:src/db",
				"file:core/src/lib.rs imports sym:rust:core:mod:src/db", "file:core/src/lib.rs imports sym:rust:core:mod:src/db/pool"}},
		{"java", []string{"a", "b"}, map[string]string{"a/src/main/java/com/x/A.java": "package com.x;\nimport com.x.db.B;\nimport com.y.C.D;\nimport java.util.List;\n", "a/src/main/java/com/x/db/B.java": "package com.x.db;\n", "b/src/main/java/com/y/C.java": "package com.y;\n"},
			[]string{"file:a/src/main/java/com/x/A.java imports sym:java:a:mod:src/main/java/com/x/db/B", "file:a/src/main/java/com/x/A.java imports sym:java:b:mod:src/main/java/com/y/C"}},
		{"php", []string{"."}, map[string]string{"app/Http/C.php": "<?php\nnamespace App\\Http;\nuse App\\Models\\User;\nrequire __DIR__ . '/h.php';\n", "app/Models/User.php": "<?php\nnamespace App\\Models;\n", "app/Http/h.php": "<?php\n"},
			[]string{"file:app/Http/C.php imports sym:php:.:mod:app/Http/h", "file:app/Http/C.php imports sym:php:.:mod:app/Models/User"}},
		{"ruby", []string{"."}, map[string]string{"lib/a.rb": "require_relative 'b/c'\nrequire 'b/d'\nrequire 'json'\n", "lib/b/c.rb": "", "lib/b/d.rb": ""},
			[]string{"file:lib/a.rb imports sym:ruby:.:mod:lib/b/c", "file:lib/a.rb imports sym:ruby:.:mod:lib/b/d"}},
		{"cpp", []string{"."}, map[string]string{"src/a.cpp": "#include \"a.h\"\n#include \"b.h\"\n#include <net/c.h>\n#include <vector>\n", "src/a.h": "", "src/b.h": "", "include/net/c.h": ""},
			[]string{"file:src/a.cpp imports sym:cpp:.:mod:include/net/c", "file:src/a.cpp imports sym:cpp:.:mod:src/b"}},
	} {
		t.Run(c.lang, func(t *testing.T) {
			root, files := tree(t, c.files)
			r := Resolver{Of: c.lang, Units: c.units}
			recs, err := r.Extract(root, claimedBy(r, files), graph.RevCommit("C1"))
			if err != nil {
				t.Fatal(err)
			}
			eq(t, "imports", edges(recs, graph.Imports), c.want)
		})
	}
}

// TestConsumer_IsUnresolved: a request names a route and never the service
// behind it, so its contract holds the unknown scope, stands unresolved and
// keeps the base symbol a service map binds it by.
func TestConsumer_IsUnresolved(t *testing.T) {
	root, files := tree(t, map[string]string{"a.py": "def a():\n    requests.get(f\"{AUTH_URL}/s/{id}\")\n"})
	r := Resolver{Of: "py", Units: []string{"."}}
	recs, err := r.Extract(root, files, graph.RevCommit("C1"))
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "consumes", edges(recs, graph.Consumes), []string{"sym:py:.:func:a.a consumes contract:http:?:GET:/s/{}"})
	for _, rec := range recs {
		if n := rec.Node; n != nil && n.Kind == "contract" && (n.Status != graph.Unresolved || n.Attrs[graph.ConsumerBaseAttr] != "AUTH_URL") {
			t.Errorf("consumer node %+v", n)
		}
	}
}

// TestInfer_NearestManifest: a unit per directory that is the nearest
// manifest of a source file; at a root no manifest marks, the root; and
// where a manifest of another language marks it, the source is left out and
// named.
func TestInfer_NearestManifest(t *testing.T) {
	units := func(inf lang.Inferred) string {
		var s []string
		for _, u := range inf.Units {
			s = append(s, u.Path)
		}
		for _, l := range inf.Left {
			s = append(s, "-"+l.Path)
		}
		return strings.Join(s, " ")
	}
	r := Resolver{Of: "ts"}
	for _, c := range []struct {
		files, others []string
		want          string
	}{
		{[]string{"package.json", "a.ts", "packages/x/package.json", "packages/x/src/b.ts", "packages/empty/package.json"}, nil, ". packages/x"},
		{[]string{"a.js", "README.md"}, nil, "."},
		{[]string{"go.mod", "web/a.ts"}, []string{"."}, "-web"},
		{[]string{"go.mod", "main.go"}, []string{"."}, ""},
	} {
		if got := units(r.InferAmong(c.files, c.others)); got != c.want {
			t.Errorf("%v: %q, want %q", c.files, got, c.want)
		}
	}
}

// TestLanguages: the seven languages of the work order, each claiming its
// own suffixes and no other's, under a name a person reads.
func TestLanguages(t *testing.T) {
	want := []string{"ts", "py", "rust", "java", "php", "ruby", "cpp"}
	if !slices.Equal(Langs(), want) {
		t.Fatalf("langs %v, want %v", Langs(), want)
	}
	for rel, l := range map[string]string{"a.ts": "ts", "a.tsx": "ts", "a.mjs": "ts", "a.py": "py", "a.rs": "rust", "A.java": "java", "a.php": "php", "a.rb": "ruby", "a.hpp": "cpp", "a.c": "cpp",
		"a.go": "", "a.min.js": "", "a.md": ""} {
		for _, k := range Langs() {
			r := Resolver{Of: k}
			if r.Claims("", rel) != (k == l) {
				t.Errorf("%s claims %s: %v", k, rel, r.Claims("", rel))
			}
			if r.Name() == "" || len(r.Manifests()) == 0 || r.Producer() == "" {
				t.Errorf("%s states no name, manifest or producer", k)
			}
		}
	}
}

// TestLeftOut_ToolOutput: a directory a build or a package manager wrote is
// left out by the marker it holds, never by its name alone.
func TestLeftOut_ToolOutput(t *testing.T) {
	root, _ := tree(t, map[string]string{"vendor/autoload.php": "", "x/vendor/a.php": "", "target/CACHEDIR.TAG": "", "out/CMakeCache.txt": ""})
	for _, c := range []struct {
		lang, rel string
		out       bool
	}{{"php", "vendor", true}, {"php", "x/vendor", false}, {"rust", "target", true}, {"rust", "x", false}, {"cpp", "out", true}, {"ts", "vendor", false}} {
		if why, ok := (Resolver{Of: c.lang}).LeftOut(root, c.rel); ok != c.out || ok && why == "" {
			t.Errorf("%s %s: left out %v (%q), want %v", c.lang, c.rel, ok, why, c.out)
		}
	}
}
