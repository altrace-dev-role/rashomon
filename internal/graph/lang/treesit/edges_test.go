package treesit

import (
	"strings"
	"testing"

	"github.com/altrace-dev-role/rashomon/internal/graph"
)

func extract(t *testing.T, l string, units []string, files map[string]string) []graph.Record {
	t.Helper()
	root, names := tree(t, files)
	r := Resolver{Of: l, Units: units}
	recs, err := r.Extract(root, claimedBy(r, names), graph.RevCommit("C1"))
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

// TestImports_OutsideTheFilesOwnRoot: a PHP test imports a class of the
// application by the layout projects share, and a bundler's alias ends at a
// file of the unit only where there is one.
func TestImports_OutsideTheFilesOwnRoot(t *testing.T) {
	php := extract(t, "php", []string{"."}, map[string]string{
		"tests/Unit/UserTest.php": "<?php\nnamespace Tests\\Unit;\nuse App\\Models\\User;\nuse Vendor\\Pkg\\Thing;\n",
		"app/Models/User.php":     "<?php\nnamespace App\\Models;\n",
	})
	eq(t, "php", edges(php, graph.Imports), []string{"file:tests/Unit/UserTest.php imports sym:php:.:mod:app/Models/User"})
	ts := extract(t, "ts", []string{"web"}, map[string]string{
		"web/src/a.ts":     "import x from '@/lib/x';\nimport y from '@/y';\nimport z from '@/gone';\nimport w from 'y';\n",
		"web/src/lib/x.ts": "", "web/y.ts": "",
	})
	eq(t, "ts", edges(ts, graph.Imports), []string{"file:web/src/a.ts imports sym:ts:web:mod:src/lib/x", "file:web/src/a.ts imports sym:ts:web:mod:y"})
}

// TestExtract_OneDeclarationPerSymbol: a header and its source are one
// module, so what both name is one symbol, declared where its body is; a
// compiled file beside its source declares nothing the source does, and a
// table a function left out reads is still that symbol's.
func TestExtract_OneDeclarationPerSymbol(t *testing.T) {
	cpp := extract(t, "cpp", []string{"."}, map[string]string{
		"a.h":   "class A { void run(int x); };\nint only(int y);\n",
		"a.cpp": "#include \"a.h\"\nvoid A::run(int x) { }\n",
	})
	eq(t, "cpp", edges(cpp, graph.Declares), []string{
		"file:a.cpp declares sym:cpp:.:method:a.A.run", "file:a.cpp declares sym:cpp:.:mod:a",
		"file:a.h declares sym:cpp:.:class:a.A", "file:a.h declares sym:cpp:.:func:a.only", "file:a.h declares sym:cpp:.:mod:a",
	})
	inline := extract(t, "cpp", []string{"."}, map[string]string{
		"c.h":   "int twice(int x) { return 2 * x; }\n",
		"c.cpp": "#include \"c.h\"\nint twice(int x);\n",
	})
	eq(t, "a body in the header", edges(inline, graph.Declares), []string{
		"file:c.cpp declares sym:cpp:.:mod:c", "file:c.h declares sym:cpp:.:func:c.twice", "file:c.h declares sym:cpp:.:mod:c",
	})
	ts := extract(t, "ts", []string{"."}, map[string]string{
		"b.js": "function f() { db.query('SELECT a FROM carts') }\n", "b.ts": "function f() {}\n", "b.d.ts": "declare function f(): void;\n",
	})
	eq(t, "ts", edges(ts, graph.Declares, graph.Reads), []string{
		"file:b.d.ts declares sym:ts:.:mod:b", "file:b.js declares sym:ts:.:mod:b", "file:b.ts declares sym:ts:.:func:b.f",
		"file:b.ts declares sym:ts:.:mod:b", "sym:ts:.:func:b.f reads tbl:carts",
	})
}

// TestConsumer_TwoBasesBindNeither: one node stands for every request of a
// route, so where two are built from different bases the node names none,
// and each edge names its own.
func TestConsumer_TwoBasesBindNeither(t *testing.T) {
	recs := extract(t, "ts", []string{"."}, map[string]string{
		"a.ts": "function a() { fetch(`${AUTH_URL}/health`) }\nfunction b() { fetch(`${BILL_URL}/health`) }\n",
	})
	var got []string
	for _, r := range recs {
		if r.Node != nil && r.Node.Kind == "contract" && r.Node.Attrs[graph.ConsumerBaseAttr] != "" {
			t.Errorf("the node names %q", r.Node.Attrs[graph.ConsumerBaseAttr])
		}
		if r.Edge != nil && r.Edge.Pred == graph.Consumes {
			got = append(got, r.Edge.Attrs[graph.ConsumerBaseAttr])
		}
	}
	eq(t, "bases", got, []string{"AUTH_URL", "BILL_URL"})
}

// TestContracts_KeepNoSecret: a user's name and password before a host, a
// query and an expression's text reach no contract.
func TestContracts_KeepNoSecret(t *testing.T) {
	for _, c := range []struct{ rel, src, want string }{
		{"a.ts", `fetch("https://bob:hunter2@api.example.com/v1/x?key=abc")`, "consumes http GET /v1/x from api.example.com"},
		{"a.ts", "fetch(`${BASE}/v1/${token('hunter2')}`)", "consumes http GET /v1/{} from BASE"},
		{"a.ts", "fetch(`https://${HOST}/v1`)", "consumes http GET /v1 from HOST"},
		{"a.php", `<?php Http::get("$this->base/v1/{$o->id}/$x[0]");`, "consumes http GET /v1/{id}/{} from base"},
		{"a.py", "requests.get(f'{BASE}/a/{{b}}/{c}')\n", "consumes http GET /a/{b}/{c} from BASE"},
		{"a.py", "def f():\n    \"SELECT a FROM docstring\"\n    return \"SELECT a FROM users\"\n", "reads table users"},
	} {
		got := contracts(t, c.rel, c.src)
		if got != c.want || strings.Contains(got, "hunter2") {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
}

// TestInfer_TopmostManifest: a build whose tool puts a manifest in every
// directory is one unit, its topmost.
func TestInfer_TopmostManifest(t *testing.T) {
	inf := Resolver{Of: "cpp"}.Infer([]string{"CMakeLists.txt", "lib/CMakeLists.txt", "lib/a.cpp"})
	if len(inf.Units) != 1 || inf.Units[0].Path != "." || inf.Units[0].From != "CMakeLists.txt" {
		t.Errorf("units %+v, want the root alone", inf.Units)
	}
}
